package workspace

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"ApiClient/internal/models"
)

// openAPIDoc 仅提取 OpenAPI 文档导入所需的字段，忽略 responses 中的大体积示例。
type openAPIDoc struct {
	OpenAPI string `json:"openapi"`
	Info    struct {
		Title   string `json:"title"`
		Version string `json:"version"`
	} `json:"info"`
	Servers []struct {
		URL string `json:"url"`
	} `json:"servers"`
	Paths map[string]map[string]json.RawMessage `json:"paths"`
}

type openAPIOperation struct {
	Summary     string              `json:"summary"`
	Description string              `json:"description"`
	Tags        []string            `json:"tags"`
	Parameters  []openAPIParameter  `json:"parameters"`
	RequestBody *openAPIRequestBody `json:"requestBody"`
}

type openAPIParameter struct {
	Name        string `json:"name"`
	In          string `json:"in"`
	Description string `json:"description"`
	Example     any    `json:"example"`
	Schema      *struct {
		Example any `json:"example"`
		Default any `json:"default"`
	} `json:"schema"`
}

type openAPIRequestBody struct {
	Content map[string]openAPIMediaType `json:"content"`
}

type openAPIMediaType struct {
	Schema   any `json:"schema"`
	Example  any `json:"example"`
	Examples map[string]struct {
		Value any `json:"value"`
	} `json:"examples"`
}

var hostWithPortPattern = regexp.MustCompile(`^[\w.-]+:\d+(/|$)`)

// ParseSwagger30 解析 OpenAPI 3.x JSON，生成导入条目及预览统计。
// 解析全部在 Go 侧完成，避免将大文件读入 WebView2 的 JS 堆。
func ParseSwagger30(data []byte, fileName string, fileSize int64) (models.SwaggerPreview, []models.SwaggerImportItem, error) {
	var doc openAPIDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return models.SwaggerPreview{}, nil, fmt.Errorf("文件不是有效的 JSON 格式: %w", err)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.") {
		return models.SwaggerPreview{}, nil, fmt.Errorf("仅支持 OpenAPI 3.x 规范文件")
	}

	baseURL := ""
	if len(doc.Servers) > 0 {
		baseURL = doc.Servers[0].URL
	}
	preview := models.SwaggerPreview{
		FileName:     fileName,
		FileSize:     fileSize,
		Title:        doc.Info.Title,
		Version:      doc.Info.Version,
		BaseURL:      baseURL,
		MethodCounts: map[string]int{},
		Warnings:     []string{},
	}
	folders := map[string]bool{}

	// 映射按路径排序，保证导入顺序稳定。
	pathKeys := make([]string, 0, len(doc.Paths))
	for pathKey := range doc.Paths {
		pathKeys = append(pathKeys, pathKey)
	}
	sort.Strings(pathKeys)

	var items []models.SwaggerImportItem
	for _, pathKey := range pathKeys {
		pathItem := doc.Paths[pathKey]
		urlValue := buildSwaggerURL(baseURL, pathKey)
		methodKeys := make([]string, 0, len(pathItem))
		for method := range pathItem {
			methodKeys = append(methodKeys, method)
		}
		sort.Strings(methodKeys)
		for _, method := range methodKeys {
			if !isSwaggerHTTPMethod(method) {
				continue
			}
			upperMethod := strings.ToUpper(method)
			var op openAPIOperation
			if err := json.Unmarshal(pathItem[method], &op); err != nil {
				preview.Warnings = append(preview.Warnings, fmt.Sprintf("%s %s: %v", upperMethod, urlValue, err))
				continue
			}

			folder := "未分类"
			if len(op.Tags) > 0 && op.Tags[0] != "" {
				folder = op.Tags[0]
			}
			name := op.Summary
			if name == "" {
				name = guessSwaggerNameFromURL(urlValue)
			}
			if name == "" {
				name = "未命名接口"
			}

			headers := make([]models.Header, 0)
			query := make([]models.QueryParam, 0)
			for _, param := range op.Parameters {
				value := swaggerParamValue(param)
				switch param.In {
				case "query":
					query = append(query, models.QueryParam{
						Key: param.Name, Value: value, Enabled: true, Description: param.Description,
					})
				case "header":
					headers = append(headers, models.Header{
						Key: param.Name, Value: value, Enabled: true, Description: param.Description,
					})
				}
			}

			bodyType, body, formData := extractSwaggerBody(op.RequestBody)
			items = append(items, models.SwaggerImportItem{
				Folder: folder,
				Request: models.Request{
					Type:        "http",
					Name:        name,
					Method:      upperMethod,
					URL:         urlValue,
					Headers:     headers,
					Query:       query,
					BodyType:    bodyType,
					Body:        body,
					FormData:    formData,
					Description: op.Description,
				},
			})
			preview.MethodCounts[upperMethod]++
			folders[folder] = true
		}
	}

	preview.Total = len(items)
	preview.FolderCount = len(folders)
	return preview, items, nil
}

func isSwaggerHTTPMethod(method string) bool {
	switch strings.ToLower(method) {
	case "get", "post", "put", "delete", "patch", "head", "options", "trace":
		return true
	default:
		return false
	}
}

func buildSwaggerURL(baseURL, path string) string {
	if strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
		return path
	}
	if hostWithPortPattern.MatchString(path) {
		return "http://" + path
	}
	normalizedPath := path
	if !strings.HasPrefix(normalizedPath, "/") {
		normalizedPath = "/" + normalizedPath
	}
	if baseURL == "" {
		return normalizedPath
	}
	return strings.TrimRight(baseURL, "/") + normalizedPath
}

func guessSwaggerNameFromURL(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		segments := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(segments) > 0 && segments[len(segments)-1] != "" {
			return segments[len(segments)-1]
		}
		return u.Hostname()
	}
	segments := strings.Split(strings.Trim(rawURL, "/"), "/")
	if len(segments) > 0 && segments[len(segments)-1] != "" {
		return segments[len(segments)-1]
	}
	return ""
}

func swaggerParamValue(param openAPIParameter) string {
	var v any
	switch {
	case param.Example != nil:
		v = param.Example
	case param.Schema != nil && param.Schema.Example != nil:
		v = param.Schema.Example
	case param.Schema != nil && param.Schema.Default != nil:
		v = param.Schema.Default
	default:
		return ""
	}
	return swaggerValueToString(v)
}

func swaggerValueToString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}

func extractSwaggerBody(requestBody *openAPIRequestBody) (string, string, []models.FormField) {
	if requestBody == nil || len(requestBody.Content) == 0 {
		return "none", "", []models.FormField{}
	}
	if media, ok := requestBody.Content["application/json"]; ok {
		return "json", extractSwaggerJSONBody(media), []models.FormField{}
	}
	if media, ok := requestBody.Content["multipart/form-data"]; ok && media.Schema != nil {
		return "form-data", "", extractSwaggerFormFields(media.Schema, true)
	}
	if media, ok := requestBody.Content["application/x-www-form-urlencoded"]; ok && media.Schema != nil {
		return "x-www-form-urlencoded", "", extractSwaggerFormFields(media.Schema, false)
	}
	if media, ok := requestBody.Content["text/plain"]; ok && media.Example != nil {
		return "text", swaggerValueToString(media.Example), []models.FormField{}
	}
	return "none", "", []models.FormField{}
}

func extractSwaggerJSONBody(media openAPIMediaType) string {
	var example any
	switch {
	case media.Example != nil:
		example = media.Example
	case media.Examples != nil && media.Examples["default"].Value != nil:
		example = media.Examples["default"].Value
	default:
		if media.Schema == nil {
			return ""
		}
		data, err := json.MarshalIndent(extractSwaggerExampleFromSchema(media.Schema), "", "  ")
		if err != nil {
			return ""
		}
		return string(data)
	}

	// 很多 OpenAPI 导出工具会把 JSON example 序列化成字符串存储。
	if str, ok := example.(string); ok {
		trimmed := strings.TrimSpace(str)
		if trimmed == "" {
			return ""
		}
		var parsed any
		if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
			if pretty, err := json.MarshalIndent(parsed, "", "  "); err == nil {
				return string(pretty)
			}
		}
		return trimmed
	}
	data, err := json.MarshalIndent(example, "", "  ")
	if err != nil {
		return swaggerValueToString(example)
	}
	return string(data)
}

func extractSwaggerFormFields(schema any, supportFile bool) []models.FormField {
	s, ok := schema.(map[string]any)
	if !ok || s["type"] != "object" {
		return []models.FormField{}
	}
	properties, ok := s["properties"].(map[string]any)
	if !ok {
		return []models.FormField{}
	}
	fields := make([]models.FormField, 0, len(properties))
	for key, raw := range properties {
		prop, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		isFile := supportFile && prop["format"] == "binary"
		fieldType := "text"
		if isFile {
			fieldType = "file"
		}
		description, _ := prop["description"].(string)
		fields = append(fields, models.FormField{
			Key:         key,
			Value:       swaggerValueToString(prop["example"]),
			Type:        fieldType,
			Enabled:     true,
			Description: description,
		})
	}
	return fields
}

func extractSwaggerExampleFromSchema(schema any) any {
	s, ok := schema.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	if example, exists := s["example"]; exists {
		return example
	}
	switch s["type"] {
	case "object":
		result := map[string]any{}
		if props, ok := s["properties"].(map[string]any); ok {
			for key, value := range props {
				result[key] = extractSwaggerExampleFromSchema(value)
			}
		}
		return result
	case "array":
		item := extractSwaggerExampleFromSchema(s["items"])
		if arr, ok := item.([]any); ok {
			return arr
		}
		return []any{item}
	case "string":
		if def, ok := s["default"]; ok {
			return def
		}
		return ""
	case "number", "integer":
		if def, ok := s["default"]; ok {
			return def
		}
		return 0
	case "boolean":
		if def, ok := s["default"]; ok {
			return def
		}
		return false
	default:
		return map[string]any{}
	}
}
