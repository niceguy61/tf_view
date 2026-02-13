package icons

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Mapper handles mapping Terraform resource types to AWS icon paths
type Mapper struct {
	iconSize    int
	basePath    string
	mappingData *MappingData
}

// MappingData represents the structure of the mapping.json file
type MappingData struct {
	TotalIcons         int                       `json:"total_icons"`
	TotalMappings      int                       `json:"total_mappings"`
	TerraformResources []TerraformResourceMapping `json:"terraform_resources"`
}

// TerraformResourceMapping represents mapping from Terraform resource types to icons
type TerraformResourceMapping struct {
	ResourceType string `json:"resource_type"`
	IconPath    string `json:"icon_path"`
	Service     string `json:"service"`
	Category    string `json:"category"`
}

// NewMapper creates a new icon mapper
func NewMapper(iconSize int) *Mapper {
	m := &Mapper{
		iconSize: iconSize,
		basePath: "icons",
	}
	m.loadMappingData()
	return m
}

// normalizePath converts Windows backslashes to forward slashes for HTML compatibility
func normalizePath(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}

// NewMapperWithPath creates a new icon mapper with custom base path
func NewMapperWithPath(iconSize int, basePath string) *Mapper {
	m := &Mapper{
		iconSize: iconSize,
		basePath: basePath,
	}
	m.loadMappingData()
	return m
}

// loadMappingData loads the mapping.json file
func (m *Mapper) loadMappingData() {
	mappingFile := filepath.Join(m.basePath, "mapping.json")
	
	data, err := os.ReadFile(mappingFile)
	if err != nil {
		// Fall back to hardcoded mapping if file doesn't exist
		m.mappingData = nil
		return
	}
	
	var mappingData MappingData
	if err := json.Unmarshal(data, &mappingData); err != nil {
		m.mappingData = nil
		return
	}
	
	m.mappingData = &mappingData
}

// GetIconPath returns the icon path for a given resource type
func (m *Mapper) GetIconPath(resourceType string) string {
	return m.GetIconPathWithService(resourceType, "")
}

// GetIconPathWithService returns the icon path for a given resource type with AWS service fallback
func (m *Mapper) GetIconPathWithService(resourceType string, awsService string) string {
	// Normalize the resource type - keep aws_ prefix for matching
	resourceTypeLower := strings.ToLower(resourceType)
	
	// Try to load from mapping.json first
	if m.mappingData != nil {
		if path := m.findIconPath(resourceType); path != "" {
			return normalizePath(path)
		}
		// Also try with normalized type (without aws_ prefix) for partial matching
		if path := m.findIconPath(resourceTypeLower); path != "" {
			return normalizePath(path)
		}
	}
	
	// Fall back to hardcoded mapping
	normalizedType := strings.TrimPrefix(resourceTypeLower, "aws_")
	if path := m.getIconPathFromHardcoded(normalizedType); path != "" {
		return normalizePath(path)
	}
	
	// Try to find icon by AWS service name
	if awsService != "" {
		if path := m.findIconByService(awsService); path != "" {
			return normalizePath(path)
		}
	}
	
	// Return default icon
	return normalizePath(m.buildDefaultIconPath())
}

// findIconPath searches for an icon path in the loaded mapping data
func (m *Mapper) findIconPath(resourceType string) string {
	if m.mappingData == nil {
		return ""
	}
	
	// Build lookup map for faster access
	lookup := make(map[string]TerraformResourceMapping)
	for _, mapping := range m.mappingData.TerraformResources {
		lookup[mapping.ResourceType] = mapping
	}
	
	// Try exact match first
	if mapping, ok := lookup[resourceType]; ok {
		return mapping.IconPath
	}
	
	// Try partial match (contains)
	for key, mapping := range lookup {
		if strings.Contains(resourceType, key) || strings.Contains(key, resourceType) {
			return mapping.IconPath
		}
	}
	
	// Try to match by prefix (e.g., "s3_bucket" -> "s3")
	for key, mapping := range lookup {
		if strings.HasPrefix(resourceType, key) || strings.HasPrefix(key, resourceType) {
			return mapping.IconPath
		}
	}
	
	return ""
}

// findIconByService searches for an icon by AWS service name
func (m *Mapper) findIconByService(serviceName string) string {
	// Map AWS service names to icon service names
	serviceToIcon := map[string]string{
		// Compute
		"EC2":           "Amazon-EC2",
		"Lambda":         "AWS-Lambda",
		"Auto Scaling":   "Auto-Scaling",
		"ECS":           "Amazon-Elastic-Container-Service",
		"EKS":           "Amazon-Elastic-Kubernetes-Service",
		"Fargate":       "AWS-Fargate",
		"ECR":           "Amazon-Elastic-Container-Registry",
		
		// Storage
		"S3":            "Amazon-Simple-Storage-Service",
		"EFS":           "Amazon-Elastic-File-System",
		"FSx":           "Amazon-FSx",
		"S3 Glacier":     "Amazon-Simple-Storage-Service-Glacier",
		
		// Database
		"RDS":           "Amazon-RDS",
		"Aurora":        "Amazon-Aurora",
		"DynamoDB":      "Amazon-DynamoDB",
		"ElastiCache":   "Amazon-ElastiCache",
		"Redshift":      "Amazon-Redshift",
		"DocumentDB":    "Amazon-DocumentDB",
		"Neptune":       "Amazon-Neptune",
		"Keyspaces":     "Amazon-Keyspaces",
		"MemoryDB":      "Amazon-MemoryDB",
		"Timestream":    "Amazon-Timestream",
		
		// Networking
		"VPC":           "Virtual-private-cloud-VPC",
		"ELB":           "Elastic-Load-Balancing",
		"CloudFront":    "Amazon-CloudFront",
		"Route 53":      "Amazon-Route-53",
		"API Gateway":   "Amazon-API-Gateway",
		"Direct Connect": "AWS-Direct-Connect",
		"Transit Gateway": "AWS-Transit-Gateway",
		"PrivateLink":   "AWS-PrivateLink",
		"VPN":           "AWS-Site-to-Site-VPN",
		
		// Security & Identity
		"IAM":           "AWS-Identity-and-Access-Management",
		"KMS":           "AWS-Key-Management-Service",
		"ACM":           "AWS-Certificate-Manager",
		"Secrets Manager": "AWS-Secrets-Manager",
		"Cognito":       "Amazon-Cognito",
		"GuardDuty":     "Amazon-GuardDuty",
		"Security Hub":  "AWS-Security-Hub",
		"WAF":           "AWS-WAF",
		"Shield":        "AWS-Shield",
		
		// Management & Governance
		"CloudWatch":    "Amazon-CloudWatch",
		"CloudFormation": "AWS-CloudFormation",
		"Config":        "AWS-Config",
		"CloudTrail":    "AWS-CloudTrail",
		"Systems Manager": "AWS-Systems-Manager",
		"Organizations": "AWS-Organizations",
		"EventBridge":   "Amazon-EventBridge",
		
		// Application Integration
		"SNS":           "Amazon-Simple-Notification-Service",
		"SQS":           "Amazon-Simple-Queue-Service",
		"MQ":            "Amazon-MQ",
		"Step Functions": "AWS-Step-Functions",
		"AppSync":       "Amazon-AppSync",
		
		// Analytics
		"Athena":        "Amazon-Athena",
		"EMR":           "Amazon-EMR",
		"Glue":          "AWS-Glue",
		"Kinesis":       "Amazon-Kinesis",
		"Kinesis Data Firehose": "Amazon-Data-Firehose",
		"Kinesis Data Analytics": "Amazon-Kinesis",
		
		// Machine Learning
		"SageMaker":     "Amazon-SageMaker",
		"Bedrock":       "Amazon-Bedrock",
		"Comprehend":    "Amazon-Comprehend",
		"Rekognition":   "Amazon-Rekognition",
		
		// Other
		"Other":         "AWS-Cloud",
	}

	// Get the icon service name
	iconServiceName, ok := serviceToIcon[serviceName]
	if !ok {
		return ""
	}

	// Build the icon path - check multiple locations
	iconFolders := []string{
		"Architecture-Service-Icons_07312025",
		"Architecture-Group-Icons_07312025",
		"Resource-Icons_07312025",
	}
	
	for _, iconFolder := range iconFolders {
		// Try different path patterns
		patterns := []string{
			fmt.Sprintf("icons/%s/Arch_%s/%d/Arch_%s_%d.svg", iconFolder, iconServiceName, m.iconSize, iconServiceName, m.iconSize),
			fmt.Sprintf("icons/%s/Arch_%s/%d/Arch_%s_%d.png", iconFolder, iconServiceName, m.iconSize, iconServiceName, m.iconSize),
			fmt.Sprintf("icons/%s/%s_%d.svg", iconFolder, iconServiceName, m.iconSize),
			fmt.Sprintf("icons/%s/%s_%d.png", iconFolder, iconServiceName, m.iconSize),
				fmt.Sprintf("icons/%s/Res_%s/%d/Res_%s_48.svg", iconFolder, iconServiceName, m.iconSize, iconServiceName),
		}
		
		for _, path := range patterns {
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
	}

	return ""
}

// getIconPathFromHardcoded returns the icon path using hardcoded mapping
func (m *Mapper) getIconPathFromHardcoded(resourceType string) string {
	// Try exact match first
	if mapping, ok := iconMapping[resourceType]; ok {
		return m.buildIconPath(mapping.iconName, mapping.category)
	}
	
	// Try partial match (contains)
	for key, mapping := range iconMapping {
		if strings.Contains(resourceType, key) || strings.Contains(key, resourceType) {
			return m.buildIconPath(mapping.iconName, mapping.category)
		}
	}
	
	// Try to match by prefix (e.g., "s3_bucket" -> "s3")
	for key, mapping := range iconMapping {
		if strings.HasPrefix(resourceType, key) || strings.HasPrefix(key, resourceType) {
			return m.buildIconPath(mapping.iconName, mapping.category)
		}
	}
	
	// Return default/generic icon
	return m.buildDefaultIconPath()
}

// buildDefaultIconPath returns the default icon path
func (m *Mapper) buildDefaultIconPath() string {
	defaultIcon := "AWS-Cloud"
	defaultIconFolder := "Architecture-Group-Icons_07312025"
	defaultServicePath := filepath.Join(m.basePath, defaultIconFolder)
	defaultSvgPath := fmt.Sprintf("%s/%s_%d.svg", defaultServicePath, defaultIcon, m.iconSize)
	
	if _, err := os.Stat(defaultSvgPath); err == nil {
		return defaultSvgPath
	}
	
	// Last resort - return the generic icon path
	return fmt.Sprintf("%s/AWS-Cloud-logo_%d.svg", defaultServicePath, m.iconSize)
}

// buildIconPath constructs the full icon path (hardcoded version)
func (m *Mapper) buildIconPath(iconName string, category string) string {
	// Determine the icon folder name
	iconFolder := "Architecture-Service-Icons_07312025"
	if category == "Group-Icons" || category == "General-Icons" {
		iconFolder = "Architecture-Group-Icons_07312025"
	}
	
	// Build path: icons/Architecture-Service-Icons_07312025/Arch_Category/size/Arch_Name_size.svg
	servicePath := filepath.Join(m.basePath, iconFolder,
		fmt.Sprintf("Arch_%s/%d", category, m.iconSize))
	
	// Try SVG first: icons/.../Arch_Category/64/Arch_Name_64.svg
	svgPath := fmt.Sprintf("%s/Arch_%s_%d.svg", servicePath, iconName, m.iconSize)
	if _, err := os.Stat(svgPath); err == nil {
		return svgPath
	}
	
	// Try PNG
	pngPath := fmt.Sprintf("%s/Arch_%s_%d.png", servicePath, iconName, m.iconSize)
	if _, err := os.Stat(pngPath); err == nil {
		return pngPath
	}
	
	// Try with @5x suffix for larger icons
	at5xSvgPath := fmt.Sprintf("%s/Arch_%s_%d@5x.svg", servicePath, iconName, m.iconSize)
	if _, err := os.Stat(at5xSvgPath); err == nil {
		return at5xSvgPath
	}
	
	// Return the default AWS Cloud icon path
	return m.buildDefaultIconPath()
}

// SetBasePath sets the base path for icons
func (m *Mapper) SetBasePath(path string) {
	m.basePath = path
	m.loadMappingData()
}

// GetIconSize returns the current icon size
func (m *Mapper) GetIconSize() int {
	return m.iconSize
}

// SetIconSize sets the icon size
func (m *Mapper) SetIconSize(size int) {
	m.iconSize = size
}

// GetMappingData returns the loaded mapping data
func (m *Mapper) GetMappingData() *MappingData {
	return m.mappingData
}

// GetAvailableIcons returns all available icons
func (m *Mapper) GetAvailableIcons() []TerraformResourceMapping {
	if m.mappingData != nil {
		return m.mappingData.TerraformResources
	}
	return []TerraformResourceMapping{}
}

// iconMapping maps Terraform resource types to their icon names and categories (fallback)
var iconMapping = map[string]struct {
	iconName string
	category string
}{
	// Compute
	"ec2":              {"Amazon-EC2", "Compute"},
	"instance":         {"Amazon-EC2", "Compute"},
	"elasticache":      {"Amazon-ElastiCache", "Compute"},
	"lambda":           {"AWS-Lambda", "Compute"},
	"lightsail":       {"Amazon-Lightsail", "Compute"},
	"autoscaling":     {"Auto-Scaling", "Compute"},
	"auto_scaling":    {"Auto-Scaling", "Compute"},

	// Storage
	"s3":              {"Amazon-Simple-Storage-Service", "Storage"},
	"bucket":          {"Amazon-Simple-Storage-Service", "Storage"},
	"ebs":             {"Amazon-Elastic-Block-Store", "Storage"},
	"volume":          {"Amazon-Elastic-Block-Store", "Storage"},
	"efs":             {"Amazon-Elastic-File-System", "Storage"},
	"fsx":             {"Amazon-FSx", "Storage"},
	"s3_on_outposts":  {"Amazon-Simple-Storage-Service", "Storage"},
	"glacier":         {"Amazon-Simple-Storage-Service-Glacier", "Storage"},

	// Database
	"rds":             {"Amazon-RDS", "Database"},
	"db_instance":     {"Amazon-RDS", "Database"},
	"dynamodb":        {"Amazon-DynamoDB", "Database"},
	"dynamodb_table":  {"Amazon-DynamoDB", "Database"},
	"aurora":          {"Amazon-Aurora", "Database"},
	"elasticsearch":   {"Amazon-OpenSearch-Service", "Database"},
	"neptune":         {"Amazon-Neptune", "Database"},
	"documentdb":      {"Amazon-DocumentDB", "Database"},
	"dms":             {"AWS-Database-Migration-Service", "Database"},

	// Networking & Content Delivery
	"vpc":             {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"subnet":          {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"security_group":  {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"internet_gateway": {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"nat_gateway":     {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"route_table":     {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"network_acl":     {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"vpc_endpoint":    {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"vpn_connection":  {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"client_vpn":      {"Virtual-private-cloud-VPC", "Networking-Content-Delivery"},
	"alb":             {"Elastic-Load-Balancing", "Networking-Content-Delivery"},
	"elb":             {"Elastic-Load-Balancing", "Networking-Content-Delivery"},
	"nlb":             {"Elastic-Load-Balancing", "Networking-Content-Delivery"},
	"gateway_lb":      {"Elastic-Load-Balancing", "Networking-Content-Delivery"},
	"api_gateway":     {"Amazon-API-Gateway", "Networking-Content-Delivery"},
	"apigateway":      {"Amazon-API-Gateway", "Networking-Content-Delivery"},
	"cloudfront":      {"Amazon-CloudFront", "Networking-Content-Delivery"},
	"route53":         {"Amazon-Route-53", "Networking-Content-Delivery"},
	"route_53":        {"Amazon-Route-53", "Networking-Content-Delivery"},
	"direct_connect":  {"AWS-Direct-Connect", "Networking-Content-Delivery"},
	"dx":              {"AWS-Direct-Connect", "Networking-Content-Delivery"},
	"global_accelerator": {"AWS-Global-Accelerator", "Networking-Content-Delivery"},
	"wafv2":           {"AWS-WAF", "Security-Identity-Compliance"},
	"waf":             {"AWS-WAF", "Security-Identity-Compliance"},

	// Security, Identity, & Compliance
	"iam":             {"AWS-Identity-and-Access-Management", "Security-Identity-Compliance"},
	"iam_role":        {"AWS-Identity-and-Access-Management", "Security-Identity-Compliance"},
	"iam_user":        {"AWS-Identity-and-Access-Management", "Security-Identity-Compliance"},
	"iam_policy":      {"AWS-Identity-and-Access-Management", "Security-Identity-Compliance"},
	"kms":             {"AWS-Key-Management-Service", "Security-Identity-Compliance"},
	"secrets_manager": {"AWS-Secrets-Manager", "Security-Identity-Compliance"},
	"acm":             {"AWS-Certificate-Manager", "Security-Identity-Compliance"},
	"shield":          {"AWS-Shield", "Security-Identity-Compliance"},
	"cognito":        {"Amazon-Cognito", "Security-Identity-Compliance"},
	"guardduty":      {"Amazon-GuardDuty", "Security-Identity-Compliance"},
	"securityhub":    {"AWS-Security-Hub", "Security-Identity-Compliance"},

	// Management & Governance
	"cloudwatch":      {"Amazon-CloudWatch", "Management-Governance"},
	"cloudformation":  {"AWS-CloudFormation", "Management-Governance"},
	"cfn":            {"AWS-CloudFormation", "Management-Governance"},
	"config":         {"AWS-Config", "Management-Governance"},
	"systems_manager": {"AWS-Systems-Manager", "Management-Governance"},
	"ssm":            {"AWS-Systems-Manager", "Management-Governance"},
	"organizations":  {"AWS-Organizations", "Management-Governance"},
	"cloudtrail":     {"AWS-CloudTrail", "Management-Governance"},

	// Application Integration
	"sqs":             {"Amazon-Simple-Queue-Service", "App-Integration"},
	"sns":             {"Amazon-Simple-Notification-Service", "App-Integration"},
	"mq":              {"Amazon-MQ", "App-Integration"},
	"eventbridge":    {"Amazon-EventBridge", "App-Integration"},
	"step_functions":  {"AWS-Step-Functions", "App-Integration"},
	"sfn":            {"AWS-Step-Functions", "App-Integration"},
	"appsync":        {"Amazon-AppSync", "App-Integration"},

	// Analytics
	"athena":          {"Amazon-Athena", "Analytics"},
	"emr":             {"Amazon-EMR", "Analytics"},
	"redshift":        {"Amazon-Redshift", "Analytics"},
	"glue":            {"AWS-Glue", "Analytics"},
	"kinesis":         {"Amazon-Kinesis", "Analytics"},
	"firehose":        {"Amazon-Data-Firehose", "Analytics"},

	// Containers
	"ecs":             {"Amazon-Elastic-Container-Service", "Containers"},
	"eks":             {"Amazon-Elastic-Kubernetes-Service", "Containers"},
	"ecr":             {"Amazon-Elastic-Container-Registry", "Containers"},
	"fargate":         {"AWS-Fargate", "Containers"},

	// Machine Learning
	"sagemaker":       {"Amazon-SageMaker", "Machine-Learning"},
	"comprehend":     {"Amazon-Comprehend", "Machine-Learning"},
	"rekognition":     {"Amazon-Rekognition", "Machine-Learning"},
	"polly":          {"Amazon-Polly", "Machine-Learning"},
	"translate":      {"Amazon-Translate", "Machine-Learning"},
	"lex":            {"Amazon-Lex", "Machine-Learning"},

	// Developer Tools
	"codecommit":     {"AWS-CodeCommit", "Developer-Tools"},
	"codebuild":      {"AWS-CodeBuild", "Developer-Tools"},
	"codedeploy":     {"AWS-CodeDeploy", "Developer-Tools"},
	"codepipeline":   {"AWS-CodePipeline", "Developer-Tools"},
	"codeartifact":   {"AWS-CodeArtifact", "Developer-Tools"},

	// Other Services
	"backup":          {"AWS-Backup", "Backup"},
	"elasticbeanstalk":{"AWS-Elastic-Beanstalk", "Deployment"},
	"amplify":        {"AWS-Amplify", "Frontend-Web"},
	"datasync":       {"AWS-DataSync", "Data-Transfer"},
	"transfer":       {"AWS-Transfer-Family", "Transfer"},
	"migration_hub":  {"AWS-Migration-Hub", "Migration"},
}
