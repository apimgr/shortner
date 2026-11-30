package graphql

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	graphqlgo "github.com/graphql-go/graphql"
)

//go:embed schema.graphql
var embeddedSchemaSDL []byte

const schemaIntrospectionQuery = `{
	__schema {
		queryType { name }
		types {
			kind name description
			fields {
				name description
				args { name description defaultValue type { kind name ofType { kind name ofType { kind name ofType { kind name } } } } }
				type { kind name ofType { kind name ofType { kind name ofType { kind name } } } }
			}
			inputFields { name description defaultValue type { kind name ofType { kind name ofType { kind name ofType { kind name } } } } }
			enumValues { name description }
			interfaces { kind name }
			possibleTypes { kind name }
		}
		directives {
			name description locations
			args { name description defaultValue type { kind name ofType { kind name ofType { kind name ofType { kind name } } } } }
		}
	}
}`

// QueryDocumentation describes one field from the executable GraphQL query type.
type QueryDocumentation struct {
	Name    string
	Summary string
	Args    []string
}

type schemaTypeRef struct {
	Kind   string         `json:"kind"`
	Name   string         `json:"name"`
	OfType *schemaTypeRef `json:"ofType"`
}

type schemaInputValue struct {
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	DefaultValue string        `json:"defaultValue"`
	Type         schemaTypeRef `json:"type"`
}

type schemaField struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Args        []schemaInputValue `json:"args"`
	Type        schemaTypeRef      `json:"type"`
}

type schemaType struct {
	Kind        string             `json:"kind"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Fields      []schemaField      `json:"fields"`
	InputFields []schemaInputValue `json:"inputFields"`
	Interfaces  []schemaTypeRef    `json:"interfaces"`
	EnumValues  []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"enumValues"`
	PossibleTypes []schemaTypeRef `json:"possibleTypes"`
}

type schemaIntrospection struct {
	Data struct {
		Schema struct {
			QueryType struct {
				Name string `json:"name"`
			} `json:"queryType"`
			Types []schemaType `json:"types"`
		} `json:"__schema"`
	} `json:"data"`
}

// IntrospectionDocument generates a deterministic JSON schema from the executable API.
func IntrospectionDocument(languages ...string) ([]byte, error) {
	schema, err := Schema(languages...)
	if err != nil {
		return nil, err
	}
	result := graphqlgo.Do(graphqlgo.Params{Schema: schema, RequestString: schemaIntrospectionQuery})
	if len(result.Errors) != 0 {
		return nil, fmt.Errorf("GraphQL schema introspection failed: %s", result.Errors[0].Message)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var value any
	if err := json.Unmarshal(encoded, &value); err != nil {
		return nil, err
	}
	encoded, err = json.MarshalIndent(sortNamedArrays(value), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

// SchemaSDLDocument generates deterministic GraphQL SDL from the executable API.
func SchemaSDLDocument(languages ...string) ([]byte, error) {
	introspection, err := IntrospectionDocument(languages...)
	if err != nil {
		return nil, err
	}
	var document schemaIntrospection
	if err := json.Unmarshal(introspection, &document); err != nil {
		return nil, fmt.Errorf("decode generated GraphQL introspection: %w", err)
	}
	return renderSchemaSDL(document)
}

// SDLDocument returns the generated GraphQL SDL embedded in the binary.
func SDLDocument(languages ...string) []byte {
	if len(languages) > 0 && languages[0] != "en" {
		if document, err := SchemaSDLDocument(languages[0]); err == nil {
			return document
		}
	}
	return append([]byte(nil), embeddedSchemaSDL...)
}

// DocumentQueries reads the query inventory from the executable GraphQL schema.
func DocumentQueries(languages ...string) ([]QueryDocumentation, error) {
	data, err := IntrospectionDocument(languages...)
	if err != nil {
		return nil, err
	}
	var document schemaIntrospection
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("decode generated GraphQL schema: %w", err)
	}
	queryType := document.Data.Schema.QueryType.Name
	for _, object := range document.Data.Schema.Types {
		if object.Name != queryType {
			continue
		}
		queries := make([]QueryDocumentation, 0, len(object.Fields))
		for _, field := range object.Fields {
			query := QueryDocumentation{Name: field.Name, Summary: field.Description}
			for _, arg := range field.Args {
				query.Args = append(query.Args, arg.Name+": "+schemaTypeName(arg.Type))
			}
			sort.Strings(query.Args)
			queries = append(queries, query)
		}
		sort.Slice(queries, func(i, j int) bool { return queries[i].Name < queries[j].Name })
		return queries, nil
	}
	return nil, fmt.Errorf("generated GraphQL schema has no query type %q", queryType)
}

func renderSchemaSDL(document schemaIntrospection) ([]byte, error) {
	queryType := document.Data.Schema.QueryType.Name
	if queryType == "" {
		return nil, fmt.Errorf("GraphQL schema has no query type")
	}
	types := append([]schemaType(nil), document.Data.Schema.Types...)
	sort.Slice(types, func(i, j int) bool { return types[i].Name < types[j].Name })
	var output strings.Builder
	fmt.Fprintf(&output, "schema {\n  query: %s\n}\n", queryType)
	for _, definition := range types {
		if definition.Name == "" || strings.HasPrefix(definition.Name, "__") || isBuiltinScalar(definition.Name) {
			continue
		}
		output.WriteByte('\n')
		writeDescription(&output, definition.Description, "")
		switch definition.Kind {
		case "SCALAR":
			fmt.Fprintf(&output, "scalar %s\n", definition.Name)
		case "OBJECT", "INTERFACE":
			keyword := "type"
			if definition.Kind == "INTERFACE" {
				keyword = "interface"
			}
			fmt.Fprintf(&output, "%s %s", keyword, definition.Name)
			if len(definition.Interfaces) > 0 {
				implemented := make([]string, 0, len(definition.Interfaces))
				for _, implementedInterface := range definition.Interfaces {
					if implementedInterface.Name != "" {
						implemented = append(implemented, implementedInterface.Name)
					}
				}
				sort.Strings(implemented)
				if len(implemented) > 0 {
					fmt.Fprintf(&output, " implements %s", strings.Join(implemented, " & "))
				}
			}
			output.WriteString(" {\n")
			for _, field := range definition.Fields {
				writeDescription(&output, field.Description, "  ")
				fmt.Fprintf(&output, "  %s", field.Name)
				if len(field.Args) > 0 {
					output.WriteByte('(')
					for i, argument := range field.Args {
						if i > 0 {
							output.WriteString(", ")
						}
						fmt.Fprintf(&output, "%s: %s", argument.Name, schemaTypeName(argument.Type))
						if argument.DefaultValue != "" {
							fmt.Fprintf(&output, " = %s", argument.DefaultValue)
						}
					}
					output.WriteByte(')')
				}
				fmt.Fprintf(&output, ": %s\n", schemaTypeName(field.Type))
			}
			output.WriteString("}\n")
		case "INPUT_OBJECT":
			fmt.Fprintf(&output, "input %s {\n", definition.Name)
			for _, field := range definition.InputFields {
				writeDescription(&output, field.Description, "  ")
				fmt.Fprintf(&output, "  %s: %s", field.Name, schemaTypeName(field.Type))
				if field.DefaultValue != "" {
					fmt.Fprintf(&output, " = %s", field.DefaultValue)
				}
				output.WriteByte('\n')
			}
			output.WriteString("}\n")
		case "ENUM":
			fmt.Fprintf(&output, "enum %s {\n", definition.Name)
			for _, value := range definition.EnumValues {
				writeDescription(&output, value.Description, "  ")
				fmt.Fprintf(&output, "  %s\n", value.Name)
			}
			output.WriteString("}\n")
		case "UNION":
			members := make([]string, 0, len(definition.PossibleTypes))
			for _, possibleType := range definition.PossibleTypes {
				if possibleType.Name != "" {
					members = append(members, possibleType.Name)
				}
			}
			sort.Strings(members)
			if len(members) > 0 {
				fmt.Fprintf(&output, "union %s = %s\n", definition.Name, strings.Join(members, " | "))
			}
		}
	}
	return []byte(output.String()), nil
}

func writeDescription(output *strings.Builder, description, indent string) {
	if description == "" {
		return
	}
	encoded, _ := json.Marshal(description)
	fmt.Fprintf(output, "%s%s\n", indent, encoded)
}

func isBuiltinScalar(name string) bool {
	switch name {
	case "String", "Boolean", "Int", "Float", "ID":
		return true
	default:
		return false
	}
}

func schemaTypeName(ref schemaTypeRef) string {
	switch ref.Kind {
	case "NON_NULL":
		if ref.OfType != nil {
			return schemaTypeName(*ref.OfType) + "!"
		}
	case "LIST":
		if ref.OfType != nil {
			return "[" + schemaTypeName(*ref.OfType) + "]"
		}
	}
	return ref.Name
}

func sortNamedArrays(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			typed[key] = sortNamedArrays(item)
		}
	case []any:
		for i, item := range typed {
			typed[i] = sortNamedArrays(item)
		}
		if len(typed) > 1 {
			allNamed := true
			for _, item := range typed {
				object, ok := item.(map[string]any)
				if !ok {
					allNamed = false
					break
				}
				if _, ok := object["name"].(string); !ok {
					allNamed = false
					break
				}
			}
			if allNamed {
				sort.Slice(typed, func(i, j int) bool {
					return typed[i].(map[string]any)["name"].(string) < typed[j].(map[string]any)["name"].(string)
				})
			}
		}
	}
	return value
}
