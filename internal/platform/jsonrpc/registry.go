package jsonrpc

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"
)

// Func — типизированный обработчик, обёрнутый генератором.
type Func func(ctx context.Context, req proto.Message) (proto.Message, error)

type method struct {
	newReq func() proto.Message
	call   Func
}

// Registry — таблица методов "Service.Method". Заполняется до запуска сервера.
type Registry struct {
	methods map[string]method
}

// NewRegistry создаёт пустой реестр.
func NewRegistry() *Registry { return &Registry{methods: map[string]method{}} }

// Register добавляет метод; newReq — фабрика пустого сообщения-запроса.
func (r *Registry) Register(name string, newReq func() proto.Message, call Func) {
	if _, ok := r.methods[name]; ok {
		panic(fmt.Sprintf("jsonrpc: method %q already registered", name))
	}
	r.methods[name] = method{newReq: newReq, call: call}
}

// Methods возвращает число зарегистрированных методов.
func (r *Registry) Methods() int { return len(r.methods) }
