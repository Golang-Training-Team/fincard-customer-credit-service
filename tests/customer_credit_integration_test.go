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

func TestCloudMapServiceIsOwnedBySharedInfrastructure(t *testing.T) {
	root := loadServiceTemplate(t)
	services := resourcesOfType(t, root, "AWS::ServiceDiscovery::Service")
	if len(services) != 0 {
		t.Fatalf("Cloud Map service count = %d, want 0 because shared infrastructure owns it", len(services))
	}
}

func TestECSServiceRegistryAndSharedNetworkImports(t *testing.T) {
	root := loadServiceTemplate(t)
	serviceProps := properties(t, resource(t, root, "ECSService"))
	assertScalar(t, requireMappingValue(t, serviceProps, "Cluster"), "!Sub", "fincard-${EnvironmentName}")

	registries := requireSequence(t, requireMappingValue(t, serviceProps, "ServiceRegistries"), 1)
	registry := registries[0]
	assertImport(t, requireMappingValue(t, registry, "RegistryArn"), "fincard-customer-credit-cloudmap-service-arn-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, registry, "Port"), "!!int", "8080")
	if mappingValue(registry, "ContainerName") != nil || mappingValue(registry, "ContainerPort") != nil {
		t.Error("SRV registration must use Port instead of a container name and port pair")
	}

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
	assertImport(t, requireMappingValue(t, props, "IntegrationUri"), "fincard-customer-credit-cloudmap-service-arn-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, props, "ConnectionType"), "!!str", "VPC_LINK")
	assertImport(t, requireMappingValue(t, props, "ConnectionId"), "fincard-vpc-link-id-${EnvironmentName}")
	assertScalar(t, requireMappingValue(t, props, "PayloadFormatVersion"), "!!str", "1.0")

	requestParameters := requireMappingValue(t, props, "RequestParameters")
	want := map[string]string{
		"overwrite:header.X-Request-Source": "fincard-api-gateway",
		"overwrite:header.X-User-Id":        "$context.authorizer.claims.sub",
		"overwrite:header.X-User-Roles":     "$context.authorizer.claims.groups",
		"overwrite:header.X-User-Email":     "$context.authorizer.claims.email",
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

func TestECSTaskRolePublishesToSharedEventBus(t *testing.T) {
	root := loadServiceTemplate(t)

	// The publish permission must stay on the task role the application code runs as,
	// not the execution role, which only pulls the image and writes logs.
	taskRolePolicies := requireSequence(
		t, requireMappingValue(t, properties(t, resource(t, root, "ECSTaskRole")), "Policies"), 2)

	var publishStatement *yaml.Node
	for _, policy := range taskRolePolicies {
		if assertPolicyName(t, policy, "EventBridgePublish") {
			statements := requireSequence(
				t, requireMappingValue(
					t, requireMappingValue(t, policy, "PolicyDocument"), "Statement"), 1)
			publishStatement = statements[0]
			break
		}
	}
	if publishStatement == nil {
		t.Fatal("ECSTaskRole must carry the EventBridgePublish policy")
	}

	assertScalar(t, requireMappingValue(t, publishStatement, "Effect"), "!!str", "Allow")
	actions := requireSequence(t, requireMappingValue(t, publishStatement, "Action"), 1)
	assertScalar(t, actions[0], "!!str", "events:PutEvents")

	// The resource must be the custom bus that fincard-infra exports, never the default bus.
	resources := requireSequence(t, requireMappingValue(t, publishStatement, "Resource"), 1)
	assertImport(t, resources[0], "fincard-event-bus-arn-${EnvironmentName}")
}

// assertPolicyName reports whether the policy node carries the wanted PolicyName.
func assertPolicyName(t *testing.T, policy *yaml.Node, want string) bool {
	t.Helper()

	name := mappingValue(policy, "PolicyName")
	if name == nil {
		t.Fatalf("policy is missing the PolicyName key: %v", policy)
	}
	return name.Value == want
}

func TestECSTaskDefinitionReceivesEventBusName(t *testing.T) {
	root := loadServiceTemplate(t)

	taskProps := properties(t, resource(t, root, "ECSTaskDefinition"))
	containers := requireSequence(t, requireMappingValue(t, taskProps, "ContainerDefinitions"), 1)
	environment := requireSequence(t, requireMappingValue(t, containers[0], "Environment"), 6)

	for _, entry := range environment {
		if name := mappingValue(entry, "Name"); name != nil && name.Value == "EVENT_BUS_NAME" {
			assertImport(t, requireMappingValue(t, entry, "Value"), "fincard-event-bus-name-${EnvironmentName}")
			return
		}
	}
	t.Fatal("ECSTaskDefinition must pass EVENT_BUS_NAME to the container")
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

func TestTaskRoleAllowsTransactionalOutboxWrites(t *testing.T) {
	root := loadServiceTemplate(t)
	taskRoleProps := properties(t, resource(t, root, "ECSTaskRole"))
	policies := requireMappingValue(t, taskRoleProps, "Policies")
	if policies.Kind != yaml.SequenceNode {
		t.Fatalf("task role policies must be a sequence, got %v", policies.Kind)
	}

	for _, policy := range policies.Content {
		if requireMappingValue(t, policy, "PolicyName").Value != "DynamoDBAccess" {
			continue
		}
		document := requireMappingValue(t, policy, "PolicyDocument")
		statements := requireMappingValue(t, document, "Statement")
		for _, statement := range statements.Content {
			actions := mappingValue(statement, "Action")
			if actions == nil || actions.Kind != yaml.SequenceNode {
				continue
			}
			for _, action := range actions.Content {
				if action.Value == "dynamodb:TransactWriteItems" {
					return
				}
			}
		}
	}

	t.Fatal("DynamoDBAccess policy must allow dynamodb:TransactWriteItems")
}
