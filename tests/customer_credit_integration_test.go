package tests

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

const serviceTemplate = "service.yaml"

func loadServiceTemplate(t *testing.T) *yaml.Node {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join("..", "cloudformation", serviceTemplate))
	if err != nil {
		t.Fatalf("read %s: %v", serviceTemplate, err)
	}

	var document yaml.Node
	if err := yaml.Unmarshal(contents, &document); err != nil {
		t.Fatalf("parse %s: %v", serviceTemplate, err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		t.Fatalf("%s must contain one YAML document with a mapping root", serviceTemplate)
	}

	return document.Content[0]
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func requireMappingValue(t *testing.T, node *yaml.Node, key string) *yaml.Node {
	t.Helper()
	value := mappingValue(node, key)
	if value == nil {
		t.Fatalf("missing mapping key %q", key)
	}
	return value
}

func requireSequence(t *testing.T, node *yaml.Node, length int) []*yaml.Node {
	t.Helper()
	if node == nil || node.Kind != yaml.SequenceNode {
		t.Fatalf("expected YAML sequence, got %v", node)
	}
	if len(node.Content) != length {
		t.Fatalf("sequence length = %d, want %d", len(node.Content), length)
	}
	return node.Content
}

func resource(t *testing.T, root *yaml.Node, logicalID string) *yaml.Node {
	t.Helper()
	resources := requireMappingValue(t, root, "Resources")
	value := mappingValue(resources, logicalID)
	if value == nil {
		t.Fatalf("missing resource %s", logicalID)
	}
	return value
}

func resourcesOfType(t *testing.T, root *yaml.Node, resourceType string) map[string]*yaml.Node {
	t.Helper()
	resources := requireMappingValue(t, root, "Resources")
	matches := make(map[string]*yaml.Node)
	for i := 0; i < len(resources.Content); i += 2 {
		candidate := resources.Content[i+1]
		typeNode := mappingValue(candidate, "Type")
		if typeNode != nil && typeNode.Value == resourceType {
			matches[resources.Content[i].Value] = candidate
		}
	}
	return matches
}

func assertScalar(t *testing.T, node *yaml.Node, tag, value string) {
	t.Helper()
	if node == nil || node.Kind != yaml.ScalarNode {
		t.Fatalf("expected scalar %s %q, got %v", tag, value, node)
	}
	if node.Tag != tag || node.Value != value {
		t.Errorf("scalar = %s %q, want %s %q", node.Tag, node.Value, tag, value)
	}
}

func assertImport(t *testing.T, node *yaml.Node, exportName string) {
	t.Helper()
	assertScalar(t, requireMappingValue(t, node, "Fn::ImportValue"), "!Sub", exportName)
}

func properties(t *testing.T, resourceNode *yaml.Node) *yaml.Node {
	t.Helper()
	return requireMappingValue(t, resourceNode, "Properties")
}

func TestEnvironmentContract(t *testing.T) {
	root := loadServiceTemplate(t)
	environment := requireMappingValue(t, requireMappingValue(t, root, "Parameters"), "EnvironmentName")
	allowed := requireSequence(t, requireMappingValue(t, environment, "AllowedValues"), 2)
	if allowed[0].Value != "dev" || allowed[1].Value != "prod" {
		t.Errorf("EnvironmentName AllowedValues = [%s %s], want [dev prod]", allowed[0].Value, allowed[1].Value)
	}
}

func TestCloudMapServiceContract(t *testing.T) {
	root := loadServiceTemplate(t)
	services := resourcesOfType(t, root, "AWS::ServiceDiscovery::Service")
	if len(services) != 1 {
		t.Fatalf("Cloud Map service count = %d, want 1", len(services))
	}
	serviceNode, ok := services["CustomerCreditDiscoveryService"]
	if !ok {
		t.Fatalf("missing CustomerCreditDiscoveryService")
	}

	props := properties(t, serviceNode)
	assertScalar(t, requireMappingValue(t, props, "Name"), "!Sub", "${AppName}-${EnvironmentName}")
	assertImport(t, requireMappingValue(t, props, "NamespaceId"), "fincard-service-discovery-namespace-id-${EnvironmentName}")

	dnsConfig := requireMappingValue(t, props, "DnsConfig")
	assertScalar(t, requireMappingValue(t, dnsConfig, "RoutingPolicy"), "!!str", "MULTIVALUE")
	dnsRecords := requireSequence(t, requireMappingValue(t, dnsConfig, "DnsRecords"), 1)
	assertScalar(t, requireMappingValue(t, dnsRecords[0], "Type"), "!!str", "SRV")
	assertScalar(t, requireMappingValue(t, dnsRecords[0], "TTL"), "!!int", "60")

	health := requireMappingValue(t, props, "HealthCheckCustomConfig")
	assertScalar(t, requireMappingValue(t, health, "FailureThreshold"), "!!int", "1")
	if mappingValue(props, "HealthCheckConfig") != nil {
		t.Error("private Cloud Map service must not define public Route 53 HealthCheckConfig")
	}
}

func TestECSServiceRegistryAndSharedNetworkImports(t *testing.T) {
	root := loadServiceTemplate(t)
	serviceProps := properties(t, resource(t, root, "ECSService"))
	assertImport(t, requireMappingValue(t, serviceProps, "Cluster"), "fincard-ecs-cluster-arn-${EnvironmentName}")

	registries := requireSequence(t, requireMappingValue(t, serviceProps, "ServiceRegistries"), 1)
	registry := registries[0]
	assertScalar(t, requireMappingValue(t, registry, "RegistryArn"), "!GetAtt", "CustomerCreditDiscoveryService.Arn")
	assertScalar(t, requireMappingValue(t, registry, "ContainerName"), "!Sub", "${AppName}-api")
	assertScalar(t, requireMappingValue(t, registry, "ContainerPort"), "!!int", "8080")

	awsvpc := requireMappingValue(t, requireMappingValue(t, serviceProps, "NetworkConfiguration"), "AwsvpcConfiguration")
	subnets := requireSequence(t, requireMappingValue(t, awsvpc, "Subnets"), 2)
	assertImport(t, subnets[0], "fincard-subnet1-id-${EnvironmentName}")
	assertImport(t, subnets[1], "fincard-subnet2-id-${EnvironmentName}")

	sgProps := properties(t, resource(t, root, "ECSServiceSecurityGroup"))
	assertImport(t, requireMappingValue(t, sgProps, "VpcId"), "fincard-vpc-id-${EnvironmentName}")
	if mappingValue(sgProps, "SecurityGroupIngress") != nil {
		t.Error("ECSServiceSecurityGroup must not contain broad inline ingress")
	}
}

func TestVpcLinkSecurityGroupIngress(t *testing.T) {
	root := loadServiceTemplate(t)
	ingressResources := resourcesOfType(t, root, "AWS::EC2::SecurityGroupIngress")
	if len(ingressResources) != 1 {
		t.Fatalf("security-group ingress resource count = %d, want 1", len(ingressResources))
	}
	ingress, ok := ingressResources["VpcLinkToCustomerCreditIngress"]
	if !ok {
		t.Fatal("missing VpcLinkToCustomerCreditIngress")
	}
	props := properties(t, ingress)
	assertScalar(t, requireMappingValue(t, props, "GroupId"), "!GetAtt", "ECSServiceSecurityGroup.GroupId")
	assertImport(t, requireMappingValue(t, props, "SourceSecurityGroupId"), "fincard-vpc-link-security-group-id-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, props, "IpProtocol"), "!!str", "tcp")
	assertScalar(t, requireMappingValue(t, props, "FromPort"), "!!int", "8080")
	assertScalar(t, requireMappingValue(t, props, "ToPort"), "!!int", "8080")
	if mappingValue(props, "CidrIp") != nil || mappingValue(props, "CidrIpv6") != nil {
		t.Error("VPC Link ingress must use SG-to-SG authorization, not a CIDR")
	}
}

func TestPrivateIntegrationContract(t *testing.T) {
	root := loadServiceTemplate(t)
	integrations := resourcesOfType(t, root, "AWS::ApiGatewayV2::Integration")
	if len(integrations) != 1 {
		t.Fatalf("API Gateway integration count = %d, want 1", len(integrations))
	}
	integration, ok := integrations["CustomerCreditApiIntegration"]
	if !ok {
		t.Fatal("missing CustomerCreditApiIntegration")
	}
	props := properties(t, integration)
	assertImport(t, requireMappingValue(t, props, "ApiId"), "fincard-http-api-id-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, props, "IntegrationType"), "!!str", "HTTP_PROXY")
	assertScalar(t, requireMappingValue(t, props, "IntegrationMethod"), "!!str", "ANY")
	assertScalar(t, requireMappingValue(t, props, "IntegrationUri"), "!GetAtt", "CustomerCreditDiscoveryService.Arn")
	assertScalar(t, requireMappingValue(t, props, "ConnectionType"), "!!str", "VPC_LINK")
	assertImport(t, requireMappingValue(t, props, "ConnectionId"), "fincard-vpc-link-id-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, props, "PayloadFormatVersion"), "!!str", "1.0")

	requestParameters := requireMappingValue(t, props, "RequestParameters")
	want := map[string]string{
		"overwrite:header.X-Request-Source": "fincard-api-gateway",
		"overwrite:header.X-User-Id":        "$context.authorizer.jwt.claims.sub",
		"overwrite:header.X-User-Roles":     "$context.authorizer.jwt.claims.groups",
		"overwrite:header.X-User-Email":     "$context.authorizer.jwt.claims.email",
		"overwrite:path":                    "$request.path",
	}
	for key, value := range want {
		assertScalar(t, requireMappingValue(t, requestParameters, key), "!!str", value)
	}
	for i := 0; i < len(requestParameters.Content); i += 2 {
		key := requestParameters.Content[i].Value
		if key == "append:header.X-Request-Source" || key == "append:header.X-User-Id" ||
			key == "append:header.X-User-Roles" || key == "append:header.X-User-Email" {
			t.Errorf("trusted header mapping %q must use overwrite, not append", key)
		}
	}
}

func TestProtectedRoutesContract(t *testing.T) {
	root := loadServiceTemplate(t)
	routes := resourcesOfType(t, root, "AWS::ApiGatewayV2::Route")
	want := map[string]string{
		"CustomersBaseRoute":         "ANY /v1/customers",
		"CustomersProxyRoute":        "ANY /v1/customers/{proxy+}",
		"CardApplicationsBaseRoute":  "ANY /v1/card-applications",
		"CardApplicationsProxyRoute": "ANY /v1/card-applications/{proxy+}",
	}
	if len(routes) != len(want) {
		t.Fatalf("service route count = %d, want %d", len(routes), len(want))
	}

	for logicalID, routeKey := range want {
		routeNode, ok := routes[logicalID]
		if !ok {
			t.Errorf("missing route %s", logicalID)
			continue
		}
		props := properties(t, routeNode)
		assertScalar(t, requireMappingValue(t, props, "RouteKey"), "!!str", routeKey)
		assertImport(t, requireMappingValue(t, props, "ApiId"), "fincard-http-api-id-${EnvironmentName}")
		assertScalar(t, requireMappingValue(t, props, "Target"), "!Sub", "integrations/${CustomerCreditApiIntegration}")
		assertScalar(t, requireMappingValue(t, props, "AuthorizationType"), "!!str", "JWT")
		assertImport(t, requireMappingValue(t, props, "AuthorizerId"), "fincard-cognito-authorizer-id-${EnvironmentName}")
	}
}

func TestPreservesExistingECSResources(t *testing.T) {
	root := loadServiceTemplate(t)
	for _, logicalID := range []string{
		"ServiceLogGroup", "ECSTaskExecutionRole", "ECSTaskRole", "ECSServiceSecurityGroup",
		"ECSTaskDefinition", "ECSService", "ECSAutoScalingTarget",
	} {
		resource(t, root, logicalID)
	}

	taskProps := properties(t, resource(t, root, "ECSTaskDefinition"))
	assertScalar(t, requireMappingValue(t, taskProps, "NetworkMode"), "!!str", "awsvpc")
	containers := requireSequence(t, requireMappingValue(t, taskProps, "ContainerDefinitions"), 1)
	assertScalar(t, requireMappingValue(t, containers[0], "Name"), "!Sub", "${AppName}-api")
	ports := requireSequence(t, requireMappingValue(t, containers[0], "PortMappings"), 1)
	assertScalar(t, requireMappingValue(t, ports[0], "ContainerPort"), "!!int", "8080")

	serviceProps := properties(t, resource(t, root, "ECSService"))
	assertScalar(t, requireMappingValue(t, serviceProps, "TaskDefinition"), "!Ref", "ECSTaskDefinition")
	assertScalar(t, requireMappingValue(t, serviceProps, "DesiredCount"), "!!int", "1")
	awsvpc := requireMappingValue(t, requireMappingValue(t, serviceProps, "NetworkConfiguration"), "AwsvpcConfiguration")
	assertScalar(t, requireMappingValue(t, awsvpc, "AssignPublicIp"), "!!str", "ENABLED")
	securityGroups := requireSequence(t, requireMappingValue(t, awsvpc, "SecurityGroups"), 1)
	assertScalar(t, securityGroups[0], "!Ref", "ECSServiceSecurityGroup")

	autoScaling := resource(t, root, "ECSAutoScalingTarget")
	assertScalar(t, requireMappingValue(t, autoScaling, "DependsOn"), "!!str", "ECSService")
	autoScalingProps := properties(t, autoScaling)
	assertScalar(t, requireMappingValue(t, autoScalingProps, "ResourceId"), "!Sub", "service/fincard-${EnvironmentName}/${AppName}-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, autoScalingProps, "MinCapacity"), "!!int", "0")
	assertScalar(t, requireMappingValue(t, autoScalingProps, "MaxCapacity"), "!!int", "1")
	requireSequence(t, requireMappingValue(t, autoScalingProps, "ScheduledActions"), 2)
}
