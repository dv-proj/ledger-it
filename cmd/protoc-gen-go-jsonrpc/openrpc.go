package main

import (
	"encoding/json"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Структуры OpenRPC 1.2; порядок полей фиксирован, map сериализуются по ключам — вывод детерминирован.
type (
	orDoc struct {
		OpenRPC    string       `json:"openrpc"`
		Info       orInfo       `json:"info"`
		Methods    []orMethod   `json:"methods"`
		Components orComponents `json:"components"`
	}
	orInfo struct {
		Title       string `json:"title"`
		Version     string `json:"version"`
		Description string `json:"description"`
	}
	orMethod struct {
		Name           string       `json:"name"`
		Summary        string       `json:"summary,omitempty"`
		Description    string       `json:"description,omitempty"`
		Tags           []orTag      `json:"tags,omitempty"`
		ParamStructure string       `json:"paramStructure"`
		Params         []orDescr    `json:"params"`
		Result         orDescr      `json:"result"`
		Errors         []orErrorRef `json:"errors,omitempty"`
	}
	orErrorRef struct {
		Ref string `json:"$ref"`
	}
	orTag struct {
		Name string `json:"name"`
	}
	orDescr struct {
		Name     string   `json:"name"`
		Required bool     `json:"required,omitempty"`
		Schema   orSchema `json:"schema"`
	}
	orComponents struct {
		Schemas map[string]orSchema `json:"schemas"`
	}
	orSchema struct {
		Ref         string              `json:"$ref,omitempty"`
		Type        string              `json:"type,omitempty"`
		Format      string              `json:"format,omitempty"`
		Description string              `json:"description,omitempty"`
		Items       *orSchema           `json:"items,omitempty"`
		Properties  map[string]orSchema `json:"properties,omitempty"`
		AddProps    *orSchema           `json:"additionalProperties,omitempty"`
	}
)

const openRPCInfo = "JSON-RPC 2.0 поверх HTTP (POST /rpc). params — только объект (protojson, имена полей как в proto). " +
	"int64 выдаётся строками, принимается строкой или числом."

func genOpenRPC(gen *protogen.Plugin, files []*protogen.File) error {
	doc := orDoc{
		OpenRPC:    "1.2.6",
		Info:       orInfo{Title: "Legder It JSON-RPC API", Version: "v1", Description: openRPCInfo},
		Methods:    []orMethod{},
		Components: orComponents{Schemas: map[string]orSchema{}},
	}
	for _, f := range files {
		for _, m := range allMessages(f.Messages) {
			doc.Components.Schemas[string(m.Desc.Name())] = messageSchema(m)
		}
		for _, s := range f.Services {
			tag := strings.TrimSuffix(string(s.Desc.Name()), "Service")
			for _, m := range s.Methods {
				text := strings.TrimSpace(string(m.Comments.Leading))
				summary, _, _ := strings.Cut(text, "\n")
				om := orMethod{
					Name: methodName(s, m), Summary: summary, Tags: []orTag{{Name: tag}}, ParamStructure: "by-name",
					Params: []orDescr{{Name: string(m.Input.Desc.Name()), Schema: orSchema{Ref: ref(m.Input.Desc)}}},
					Result: orDescr{Name: string(m.Output.Desc.Name()), Schema: orSchema{Ref: ref(m.Output.Desc)}},
				}
				if text != summary {
					om.Description = text
				}
				doc.Methods = append(doc.Methods, om)
			}
		}
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	gen.NewGeneratedFile("openrpc.json", "").P(string(b))
	return nil
}

func ref(m protoreflect.MessageDescriptor) string { return "#/components/schemas/" + string(m.Name()) }

func allMessages(ms []*protogen.Message) []*protogen.Message {
	var out []*protogen.Message
	for _, m := range ms {
		if m.Desc.IsMapEntry() {
			continue
		}
		out = append(out, m)
		out = append(out, allMessages(m.Messages)...)
	}
	return out
}

func messageSchema(m *protogen.Message) orSchema {
	s := orSchema{Type: "object", Description: oneLine(m.Comments.Leading), Properties: map[string]orSchema{}}
	for _, f := range m.Fields {
		fs := fieldSchema(f.Desc)
		fs.Description = oneLine(f.Comments.Leading)
		s.Properties[string(f.Desc.Name())] = fs
	}
	return s
}

func fieldSchema(f protoreflect.FieldDescriptor) orSchema {
	switch {
	case f.IsMap():
		v := scalarSchema(f.MapValue())
		return orSchema{Type: "object", AddProps: &v}
	case f.IsList():
		it := scalarSchema(f)
		return orSchema{Type: "array", Items: &it}
	}
	return scalarSchema(f)
}

func scalarSchema(f protoreflect.FieldDescriptor) orSchema {
	switch f.Kind() {
	case protoreflect.BoolKind:
		return orSchema{Type: "boolean"}
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return orSchema{Type: "integer", Format: "int32"}
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return orSchema{Type: "integer", Format: "uint32"}
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return orSchema{Type: typeString, Format: "int64"}
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return orSchema{Type: typeString, Format: "uint64"}
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return orSchema{Type: "number"}
	case protoreflect.BytesKind:
		return orSchema{Type: typeString, Format: "byte"}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return orSchema{Ref: ref(f.Message())}
	}
	return orSchema{Type: typeString} // string, enum
}

func oneLine(c protogen.Comments) string {
	return strings.Join(strings.Fields(string(c)), " ")
}

// typeString — тип JSON Schema «строка».
const typeString = "string"
