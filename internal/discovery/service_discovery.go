package discovery

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ServiceDiscovery discovers service dependencies from codebase
type ServiceDiscovery struct {
	basePath string
}

// DiscoveryResult contains all discovered service information
type DiscoveryResult struct {
	HTTPClients     []*HTTPClientRef
	GRPCClients     []*GRPCClientRef
	DatabaseClients []*DatabaseClientRef
	MessageQueues   []*MessageQueueRef
	ServiceURLs     map[string][]string
}

// HTTPClientRef represents an HTTP client reference in code
type HTTPClientRef struct {
	File        string
	Line        int
	BaseURL     string
	ServiceName string
	ClientType  string
}

// GRPCClientRef represents a gRPC client reference
type GRPCClientRef struct {
	File        string
	Line        int
	Address     string
	ServiceName string
}

// DatabaseClientRef represents a database connection
type DatabaseClientRef struct {
	File     string
	Line     int
	Type     string // postgres, mysql, redis, mongodb, etc.
	Host     string
}

// MessageQueueRef represents a message queue connection
type MessageQueueRef struct {
	File     string
	Line     int
	Type     string // kafka, rabbitmq, sqs, etc.
	Broker   string
}

// Detection patterns for various languages and frameworks
var (
	httpClientPatterns = []struct {
		name    string
		pattern *regexp.Regexp
		urlIdx  int // Index of URL in capture groups
	}{
		// Go
		{"go-http", regexp.MustCompile(`http\.(?:Get|Post|Put|Delete|NewRequest)\([^,]*,\s*["']+(https?://[^"']+)["']+`), 1},
		{"go-baseurl", regexp.MustCompile(`(?:baseURL|BaseURL|base_url)\s*[:=]+\s*["']+(https?://[^"']+)["']+`), 1},
		// JavaScript/TypeScript
		{"axios", regexp.MustCompile(`axios\.(?:get|post|put|delete)\s*\(\s*["']+(https?://[^"']+)["']+`), 1},
		{"fetch", regexp.MustCompile(`fetch\s*\(\s*["']+(https?://[^"']+)["']+`), 1},
		// Python
		{"requests", regexp.MustCompile(`requests\.(?:get|post|put|delete)\s*\(\s*["']+(https?://[^"']+)["']+`), 1},
		{"urllib", regexp.MustCompile(`urllib\.request\.urlopen\s*\(\s*["']+(https?://[^"']+)["']+`), 1},
		// Java
		{"java-url", regexp.MustCompile(`new\s+URL\s*\(\s*["']+(https?://[^"']+)["']+`), 1},
	}

	grpcPatterns = []struct {
		name    string
		pattern *regexp.Regexp
		addrIdx int
	}{
		{"go-grpc", regexp.MustCompile(`grpc\.Dial\s*\(\s*["']+([^"']+)["']+`), 1},
		{"java-grpc", regexp.MustCompile(`ManagedChannelBuilder\.forAddress\s*\(\s*["']+([^"']+)["']+`), 1},
		{"python-grpc", regexp.MustCompile(`grpc\.insecure_channel\s*\(\s*["']+([^"']+)["']+`), 1},
	}

	databasePatterns = []struct {
		dbType  string
		pattern *regexp.Regexp
		hostIdx int
	}{
		{"postgres", regexp.MustCompile(`(?:postgres|postgresql)://(?:[^@]+@)?([^:/]+)`), 1},
		{"mysql", regexp.MustCompile(`(?:mysql)://(?:[^@]+@)?([^:/]+)`), 1},
		{"redis", regexp.MustCompile(`redis://([^:/]+)`), 1},
		{"mongodb", regexp.MustCompile(`mongodb://(?:[^@]+@)?([^:/]+)`), 1},
		{"cassandra", regexp.MustCompile(`cassandra://([^:/]+)`), 1},
	}

	messageQueuePatterns = []struct {
		mqType  string
		pattern *regexp.Regexp
		hostIdx int
	}{
		{"kafka", regexp.MustCompile(`(?:kafka\.NewClient|KafkaConsumer|KafkaProducer).*?(?:bootstrap\.servers|brokers?).*?["']+([^"':,]+)`), 1},
		{"rabbitmq", regexp.MustCompile(`amqp://(?:[^@]+@)?([^:/]+)`), 1},
		{"sqs", regexp.MustCompile(`sqs\.([^.]+)\.amazonaws\.com`), 1},
	}
)

// NewServiceDiscovery creates a new service discovery instance
func NewServiceDiscovery(basePath string) *ServiceDiscovery {
	return &ServiceDiscovery{
		basePath: basePath,
	}
}

// DiscoverAll discovers all service dependencies
func (sd *ServiceDiscovery) DiscoverAll() (*DiscoveryResult, error) {
	result := &DiscoveryResult{
		HTTPClients:     make([]*HTTPClientRef, 0),
		GRPCClients:     make([]*GRPCClientRef, 0),
		DatabaseClients: make([]*DatabaseClientRef, 0),
		MessageQueues:   make([]*MessageQueueRef, 0),
		ServiceURLs:     make(map[string][]string),
	}

	// Walk through all code files
	err := filepath.Walk(sd.basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip files with errors
		}

		// Skip directories and non-code files
		if info.IsDir() {
			// Skip common non-code directories
			if strings.Contains(path, "node_modules") ||
				strings.Contains(path, ".git") ||
				strings.Contains(path, "vendor") ||
				strings.Contains(path, "venv") {
				return filepath.SkipDir
			}
			return nil
		}

		// Only process code files
		ext := filepath.Ext(path)
		if !isCodeFile(ext) {
			return nil
		}

		// Scan file
		sd.scanFile(path, result)
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}

	// Build service URL map
	for _, client := range result.HTTPClients {
		serviceName := extractServiceNameFromURL(client.BaseURL)
		if serviceName != "" {
			result.ServiceURLs[serviceName] = append(result.ServiceURLs[serviceName], client.BaseURL)
		}
	}

	return result, nil
}

// scanFile scans a single file for service references
func (sd *ServiceDiscovery) scanFile(filePath string, result *DiscoveryResult) {
	file, err := os.Open(filePath)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		// Scan for HTTP clients
		for _, pattern := range httpClientPatterns {
			if matches := pattern.pattern.FindStringSubmatch(line); len(matches) > pattern.urlIdx {
				url := matches[pattern.urlIdx]
				result.HTTPClients = append(result.HTTPClients, &HTTPClientRef{
					File:        filePath,
					Line:        lineNum,
					BaseURL:     url,
					ServiceName: extractServiceNameFromURL(url),
					ClientType:  pattern.name,
				})
			}
		}

		// Scan for gRPC clients
		for _, pattern := range grpcPatterns {
			if matches := pattern.pattern.FindStringSubmatch(line); len(matches) > pattern.addrIdx {
				address := matches[pattern.addrIdx]
				result.GRPCClients = append(result.GRPCClients, &GRPCClientRef{
					File:        filePath,
					Line:        lineNum,
					Address:     address,
					ServiceName: extractServiceNameFromAddress(address),
				})
			}
		}

		// Scan for database connections
		for _, pattern := range databasePatterns {
			if matches := pattern.pattern.FindStringSubmatch(line); len(matches) > pattern.hostIdx {
				host := matches[pattern.hostIdx]
				result.DatabaseClients = append(result.DatabaseClients, &DatabaseClientRef{
					File: filePath,
					Line: lineNum,
					Type: pattern.dbType,
					Host: host,
				})
			}
		}

		// Scan for message queues
		for _, pattern := range messageQueuePatterns {
			if matches := pattern.pattern.FindStringSubmatch(line); len(matches) > pattern.hostIdx {
				broker := matches[pattern.hostIdx]
				result.MessageQueues = append(result.MessageQueues, &MessageQueueRef{
					File:   filePath,
					Line:   lineNum,
					Type:   pattern.mqType,
					Broker: broker,
				})
			}
		}
	}
}

// ExtractServiceNames returns unique list of discovered service names
func (sd *ServiceDiscovery) ExtractServiceNames() []string {
	result, err := sd.DiscoverAll()
	if err != nil {
		return []string{}
	}

	serviceSet := make(map[string]bool)

	for _, client := range result.HTTPClients {
		if client.ServiceName != "" {
			serviceSet[client.ServiceName] = true
		}
	}

	for _, client := range result.GRPCClients {
		if client.ServiceName != "" {
			serviceSet[client.ServiceName] = true
		}
	}

	services := make([]string, 0, len(serviceSet))
	for service := range serviceSet {
		services = append(services, service)
	}

	return services
}

// Helper functions

func isCodeFile(ext string) bool {
	codeExts := map[string]bool{
		".go":   true,
		".js":   true,
		".ts":   true,
		".jsx":  true,
		".tsx":  true,
		".py":   true,
		".java": true,
		".rs":   true,
		".rb":   true,
		".php":  true,
		".cs":   true,
		".cpp":  true,
		".c":    true,
		".h":    true,
	}
	return codeExts[ext]
}

func extractServiceNameFromURL(url string) string {
	// Try to extract service name from URL patterns like:
	// https://api-service.example.com -> api-service
	// https://example.com/api/v1/service -> service
	// http://localhost:8080 -> localhost

	// Remove protocol
	url = strings.TrimPrefix(url, "https://")
	url = strings.TrimPrefix(url, "http://")

	// Get host part
	parts := strings.Split(url, "/")
	if len(parts) == 0 {
		return ""
	}
	host := parts[0]

	// Remove port
	host = strings.Split(host, ":")[0]

	// Extract service name from subdomain or hostname
	hostParts := strings.Split(host, ".")
	if len(hostParts) > 0 {
		// Use first part as service name
		serviceName := hostParts[0]
		// Clean up common prefixes
		serviceName = strings.TrimPrefix(serviceName, "api-")
		serviceName = strings.TrimPrefix(serviceName, "service-")
		return serviceName
	}

	return ""
}

func extractServiceNameFromAddress(address string) string {
	// Extract service name from address like:
	// api-service:9090 -> api-service
	// localhost:50051 -> localhost

	host := strings.Split(address, ":")[0]
	host = strings.TrimPrefix(host, "service-")
	return host
}
