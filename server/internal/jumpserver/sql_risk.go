package jumpserver

import (
	"encoding/json"
	"slices"
	"strings"

	pgquery "github.com/wasilibs/go-pgquery"
)

func readOnlySQL(query string) bool {
	tree, err := pgquery.ParseToJSON(query)
	if err != nil {
		return false
	}
	var parsed struct {
		Statements []struct {
			Statement map[string]any `json:"stmt"`
		} `json:"stmts"`
	}
	if json.Unmarshal([]byte(tree), &parsed) != nil || len(parsed.Statements) == 0 {
		return false
	}
	for _, statement := range parsed.Statements {
		if !readOnlySQLNode(statement.Statement) {
			return false
		}
	}
	return true
}

// Every statement in the tree is inspected, including data-changing CTEs.
func readOnlySQLNode(value any) bool {
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			if !readOnlySQLNode(item) {
				return false
			}
		}
	case map[string]any:
		for key, child := range value {
			if strings.HasSuffix(key, "Stmt") && key != "SelectStmt" && key != "VariableShowStmt" {
				return false
			}
			switch key {
			case "intoClause", "lockingClause", "NextValueExpr":
				return false
			case "FuncCall":
				call, ok := child.(map[string]any)
				if !ok || !readOnlySQLName(call["funcname"], []string{"count", "sum", "min", "max", "avg", "length", "lower", "upper", "coalesce", "nullif", "current_database", "version", "now", "string_agg", "to_char", "timezone", "date_trunc", "extract", "round", "abs", "concat", "concat_ws", "json_agg", "jsonb_agg", "array_agg"}) {
					return false
				}
			case "TypeName", "typeName":
				cast, ok := child.(map[string]any)
				if !ok || !readOnlySQLName(cast["names"], []string{"text", "varchar", "bpchar", "int2", "int4", "int8", "numeric", "float4", "float8", "bool", "date", "time", "timetz", "timestamp", "timestamptz", "interval", "uuid", "json", "jsonb"}) {
					return false
				}
			case "A_Expr":
				expression, ok := child.(map[string]any)
				if !ok || !readOnlySQLName(expression["name"], []string{"=", "<>", "<", ">", "<=", ">=", "+", "-", "*", "/", "%", "||", "~", "~*", "!~", "!~*", "~~", "~~*", "!~~", "!~~*"}) {
					return false
				}
			}
			if !readOnlySQLNode(child) {
				return false
			}
		}
	}
	return true
}

func readOnlySQLName(value any, allowed []string) bool {
	parts, ok := value.([]any)
	if !ok || len(parts) < 1 || len(parts) > 2 {
		return false
	}
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		node, ok := part.(map[string]any)
		if !ok {
			return false
		}
		literal, ok := node["String"].(map[string]any)
		if !ok {
			return false
		}
		name, ok := literal["sval"].(string)
		if !ok {
			return false
		}
		names = append(names, name)
	}
	return (len(names) == 1 || names[0] == "pg_catalog") && slices.Contains(allowed, names[len(names)-1])
}
