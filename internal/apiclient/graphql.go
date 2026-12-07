package apiclient

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// IntrospectionQuery asks a GraphQL endpoint for its schema (types, fields with arguments, descriptions).
const IntrospectionQuery = `query IntrospectionQuery {
  __schema {
    queryType { name }
    mutationType { name }
    subscriptionType { name }
    types {
      kind name description
      fields(includeDeprecated: true) {
        name description isDeprecated
        args { name description type { ...TypeRef } defaultValue }
        type { ...TypeRef }
      }
      inputFields { name description type { ...TypeRef } defaultValue }
      enumValues(includeDeprecated: true) { name description }
    }
  }
}
fragment TypeRef on __Type {
  kind name
  ofType { kind name ofType { kind name ofType { kind name ofType { kind name } } } }
}`

type typeRef struct {
	Kind   string   `json:"kind"`
	Name   *string  `json:"name"`
	OfType *typeRef `json:"ofType"`
}

// String writes a type reference the way GraphQL documents do: [User!]!.
func (t *typeRef) String() string {
	if t == nil {
		return ""
	}
	switch t.Kind {
	case "NON_NULL":
		return t.OfType.String() + "!"
	case "LIST":
		return "[" + t.OfType.String() + "]"
	}
	if t.Name != nil {
		return *t.Name
	}
	return ""
}

// named is the innermost named type of a reference.
func (t *typeRef) named() string {
	for t != nil {
		if t.Name != nil {
			return *t.Name
		}
		t = t.OfType
	}
	return ""
}

// SchemaArg is one argument of a field.
type SchemaArg struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Default     string `json:"default,omitempty"`
}

// SchemaField is a field of a type.
type SchemaField struct {
	Name        string      `json:"name"`
	Type        string      `json:"type"`
	Named       string      `json:"named"` // the named type it returns (to expand it)
	Description string      `json:"description,omitempty"`
	Deprecated  bool        `json:"deprecated,omitempty"`
	Args        []SchemaArg `json:"args,omitempty"`
}

// SchemaType is a type of the schema.
type SchemaType struct {
	Name        string        `json:"name"`
	Kind        string        `json:"kind"`
	Description string        `json:"description,omitempty"`
	Fields      []SchemaField `json:"fields,omitempty"`
	Enum        []string      `json:"enum,omitempty"`
}

// Schema is what the GraphQL page explores.
type Schema struct {
	Query        string       `json:"query,omitempty"`
	Mutation     string       `json:"mutation,omitempty"`
	Subscription string       `json:"subscription,omitempty"`
	Types        []SchemaType `json:"types"`
}

// ParseIntrospection reads an introspection answer. An "errors" array (introspection off) or a body without a
// schema is an error that says so.
func ParseIntrospection(body string) (*Schema, error) {
	var raw struct {
		Data *struct {
			Schema *struct {
				QueryType, MutationType, SubscriptionType *struct{ Name string }
				Types                                     []struct {
					Kind, Description string
					Name              string
					Fields            []struct {
						Name, Description string
						IsDeprecated      bool
						Args              []struct {
							Name         string
							Description  string
							Type         *typeRef
							DefaultValue *string
						}
						Type *typeRef
					}
					InputFields []struct {
						Name, Description string
						Type              *typeRef
						DefaultValue      *string
					}
					EnumValues []struct{ Name string }
				}
			} `json:"__schema"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		return nil, fmt.Errorf("the answer is not GraphQL JSON: %v", err)
	}
	if len(raw.Errors) > 0 {
		var msgs []string
		for _, e := range raw.Errors {
			msgs = append(msgs, e.Message)
		}
		return nil, fmt.Errorf("the endpoint refused introspection: %s", strings.Join(msgs, "; "))
	}
	if raw.Data == nil || raw.Data.Schema == nil {
		return nil, fmt.Errorf("the answer holds no schema")
	}
	sc := raw.Data.Schema
	out := &Schema{}
	if sc.QueryType != nil {
		out.Query = sc.QueryType.Name
	}
	if sc.MutationType != nil {
		out.Mutation = sc.MutationType.Name
	}
	if sc.SubscriptionType != nil {
		out.Subscription = sc.SubscriptionType.Name
	}
	for _, t := range sc.Types {
		if strings.HasPrefix(t.Name, "__") {
			continue
		}
		st := SchemaType{Name: t.Name, Kind: t.Kind, Description: t.Description}
		for _, f := range t.Fields {
			sf := SchemaField{Name: f.Name, Type: f.Type.String(), Named: f.Type.named(), Description: f.Description, Deprecated: f.IsDeprecated}
			for _, a := range f.Args {
				sa := SchemaArg{Name: a.Name, Type: a.Type.String(), Description: a.Description}
				if a.DefaultValue != nil {
					sa.Default = *a.DefaultValue
				}
				sf.Args = append(sf.Args, sa)
			}
			st.Fields = append(st.Fields, sf)
		}
		for _, f := range t.InputFields {
			st.Fields = append(st.Fields, SchemaField{Name: f.Name, Type: f.Type.String(), Named: f.Type.named(), Description: f.Description})
		}
		for _, e := range t.EnumValues {
			st.Enum = append(st.Enum, e.Name)
		}
		out.Types = append(out.Types, st)
	}
	sort.Slice(out.Types, func(i, j int) bool { return out.Types[i].Name < out.Types[j].Name })
	return out, nil
}
