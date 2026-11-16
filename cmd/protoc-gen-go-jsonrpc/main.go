// Команда protoc-gen-go-jsonrpc - плагин protoc: по сервисам из .proto генерирует интерфейсы
// серверов и регистрацию их методов в JSON-RPC сервере (internal/jsonrpc).
package main

import (
	"fmt"
	"os"

	"google.golang.org/protobuf/compiler/protogen"
)

func main() {
	protogen.Options{}.Run(func(gen *protogen.Plugin) error {
		for _, f := range gen.Files {
			if !f.Generate || len(f.Services) == 0 {
				continue
			}
			if err := generateFile(gen, f); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return err
			}
		}
		return nil
	})
}
