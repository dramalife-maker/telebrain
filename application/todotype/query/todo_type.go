// Package query holds the todo type read use cases.
package query

import (
	"context"
	"fmt"

	"telebrain/domain/todo"
)

// ListTodoTypes lists the todo types.
type ListTodoTypes struct {
	repository todo.TypeRepository
}

// NewListTodoTypes creates the query.
func NewListTodoTypes(repository todo.TypeRepository) *ListTodoTypes {
	return &ListTodoTypes{repository: repository}
}

// Handle returns the types ordered by sort order then id.
func (query *ListTodoTypes) Handle(ctx context.Context) ([]todo.Type, error) {
	types, err := query.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list todo types: %w", err)
	}
	return types, nil
}

// TypeCatalog is the todo types with the connectors they route to.
type TypeCatalog struct {
	Types      []todo.Type
	Connectors todo.ConnectorCatalog
}

// GetTypeCatalog reads the todo types together with the connector catalog.
type GetTypeCatalog struct {
	types      todo.TypeRepository
	connectors todo.ConnectorReader
}

// NewGetTypeCatalog creates the query.
func NewGetTypeCatalog(types todo.TypeRepository, connectors todo.ConnectorReader) *GetTypeCatalog {
	return &GetTypeCatalog{types: types, connectors: connectors}
}

// Handle returns the types and the connector catalog.
func (query *GetTypeCatalog) Handle(ctx context.Context) (TypeCatalog, error) {
	types, err := query.types.List(ctx)
	if err != nil {
		return TypeCatalog{}, fmt.Errorf("list todo types: %w", err)
	}
	catalog, err := query.connectors.Catalog(ctx)
	if err != nil {
		return TypeCatalog{}, fmt.Errorf("read connector catalog: %w", err)
	}
	return TypeCatalog{Types: types, Connectors: catalog}, nil
}
