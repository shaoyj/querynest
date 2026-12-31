package mcp

// Tool 描述一个 MCP 工具及其对应的本地 HTTP API。
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	Route       string   // 对应的 API 路由（"METHOD /api/..."），用于覆盖校验
	Path        string   // 实际请求路径模板，{参数名} 取自工具参数
	Query       []string // 走查询串的参数名；其余非路径参数作为 JSON 请求体
	Raw         bool     // 响应为原始字节（CSV 导出等），区分于 JSON
}

var catalog = buildCatalog()

// Catalog 返回全部 MCP 工具定义。
func Catalog() []Tool { return catalog }

// Find 按名称查找工具。
func Find(name string) (Tool, bool) {
	for _, t := range catalog {
		if t.Name == name {
			return t, true
		}
	}
	return Tool{}, false
}

const (
	connPath  = "/api/connections/{connectionId}"
	dbPath    = connPath + "/databases/{database}"
	tablePath = dbPath + "/tables/{table}"
)

func connParam() map[string]any  { return Str("数据源 ID（来自 list_connections）") }
func dbParam() map[string]any    { return Str("数据库名") }
func tableParam() map[string]any { return Str("表名") }

func connectionInputProps() map[string]any {
	return map[string]any{
		"name":           Str("数据源名称（留空默认 host:port）"),
		"type":           Enum("引擎类型，默认 mysql", "mysql", "redis"),
		"host":           Str("主机地址"),
		"port":           Int("端口（MySQL 默认 3306，Redis 默认 6379）"),
		"user":           Str("用户名（Redis 可留空表示仅密码认证）"),
		"password":       Str("密码（仅用于本次调用，不会在任何查询接口返回）"),
		"clearPassword":  Bool("是否清除已保存的密码（仅更新时生效）"),
		"database":       Str("默认数据库（Redis 为逻辑库序号 0-63）"),
		"charset":        Str("MySQL 连接字符集，默认 utf8mb4"),
		"connectTimeout": Int("连接超时秒数（1-60，默认 8）"),
		"accessMode":     Enum("操作权限模式，默认 readonly", "readonly", "normal", "admin"),
		"groupId":        Str("所属分组 ID（来自 list_groups）"),
	}
}

func filterSchema() map[string]any {
	return Object(map[string]any{
		"column": Str("字段名"),
		"op":     Enum("操作符", "=", "!=", ">", ">=", "<", "<=", "like", "not like", "in", "not in", "between", "is null", "is not null"),
		"value":  Str("值（in/not in 用逗号分隔多个值；is null / is not null 可省略）"),
		"value2": Str("between 的上限"),
	}, "column", "op")
}

func sortSchema() map[string]any {
	return Object(map[string]any{
		"column": Str("字段名"),
		"desc":   Bool("是否降序"),
	}, "column")
}

func rowsQueryProps() map[string]any {
	return map[string]any{
		"filters":     Array(filterSchema(), "筛选条件（多个条件之间默认 AND，可用 filterLogic 改为 OR）"),
		"filterLogic": Enum("多个筛选条件的组合方式：and 全部满足（默认），or 任一满足", "and", "or"),
		"search":      Str("在字符字段中模糊搜索"),
		"sort":        Array(sortSchema(), "排序规则"),
		"page":        Int("页码（从 1 开始，默认 1）"),
		"pageSize":    Int("每页行数（1-500，默认 100）"),
		"count":       Bool("是否统计总行数（默认 true）"),
	}
}

func columnDefSchema() map[string]any {
	return Object(map[string]any{
		"name":          Str("字段名"),
		"type":          Str("完整列类型，如 varchar(255)、int unsigned"),
		"notNull":       Bool("是否 NOT NULL"),
		"defaultMode":   Enum("默认值模式：none 无默认 / null DEFAULT NULL / value 字面量 / expr 受支持的表达式", "none", "null", "value", "expr"),
		"defaultValue":  Str("defaultMode 为 value / expr 时的默认值"),
		"autoIncrement": Bool("是否自增"),
		"comment":       Str("字段注释"),
		"first":         Bool("是否放到第一列（alter add/modify 时有效）"),
		"after":         Str("放到指定字段之后（alter add/modify 时有效）"),
	}, "name", "type")
}

func indexDefSchema() map[string]any {
	return Object(map[string]any{
		"name":    Str("索引名（主键可用 PRIMARY）"),
		"primary": Bool("是否主键"),
		"unique":  Bool("是否唯一索引"),
		"columns": Array(Object(map[string]any{
			"name":   Str("字段名"),
			"length": Int("前缀长度（可空）"),
			"desc":   Bool("是否降序（可空）"),
		}, "name"), "索引字段列表"),
	}, "name", "columns")
}

func alterOpSchema() map[string]any {
	return Object(map[string]any{
		"action":       Enum("变更动作", "add_column", "modify_column", "drop_column", "add_index", "drop_index", "rename_table", "comment"),
		"column":       columnDefSchema(),
		"originalName": Str("modify_column 时的原字段名（改名场景使用）"),
		"name":         Str("drop_column / drop_index 的字段名或索引名"),
		"index":        indexDefSchema(),
		"newName":      Str("rename_table 的新表名"),
		"comment":      Str("表注释（comment 动作）"),
	}, "action")
}

func cellInputMapSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "字段名 → 单元格输入对象的映射；每个值为 {\"set\":true,\"value\":\"文本值\"} 或 {\"set\":true,\"null\":true}",
		"additionalProperties": Object(map[string]any{
			"set":   Bool("是否写入该列（必须为 true 才会生效）"),
			"null":  Bool("是否写入 NULL"),
			"value": Str("文本值（null 为 false 时生效）"),
		}, "set"),
	}
}

func buildCatalog() []Tool {
	connectionInput := connectionInputProps()
	rowsQuery := rowsQueryProps()
	tools := []Tool{
		// ---------- 元信息与设置 ----------
		{
			Name:        "get_meta",
			Description: "获取 QueryNest 版本、系统凭据库是否可用、当前会话令牌等元信息。",
			Schema:      Object(map[string]any{}),
			Route:       "GET /api/meta",
			Path:        "/api/meta",
		},
		{
			Name:        "get_settings",
			Description: "读取界面设置：主题（theme）以及已保存的界面偏好（prefs）。",
			Schema:      Object(map[string]any{}),
			Route:       "GET /api/settings",
			Path:        "/api/settings",
		},
		{
			Name:        "set_theme",
			Description: "设置界面主题为 light 或 dark。",
			Schema:      Object(map[string]any{"theme": Enum("主题", "light", "dark")}, "theme"),
			Route:       "PUT /api/settings",
			Path:        "/api/settings",
		},
		{
			Name:        "save_prefs",
			Description: "保存或删除界面偏好（键必须以 querynest. 开头，值为字符串；传 null 表示删除）。",
			Schema: Object(map[string]any{
				"prefs": map[string]any{
					"type":        "object",
					"description": "偏好键值对，键需以 querynest. 开头",
					"additionalProperties": map[string]any{
						"type": []string{"string", "null"},
					},
				},
			}, "prefs"),
			Route: "PUT /api/settings/prefs",
			Path:  "/api/settings/prefs",
		},

		// ---------- 分组 ----------
		{
			Name:        "list_groups",
			Description: "列出全部分组（数据源分组与 SQL 收藏分组）。",
			Schema:      Object(map[string]any{}),
			Route:       "GET /api/groups",
			Path:        "/api/groups",
		},
		{
			Name:        "create_group",
			Description: "新建分组：kind 为 connection（数据源分组）或 query（SQL 收藏分组）。",
			Schema: Object(map[string]any{
				"kind": Enum("分组类型", "connection", "query"),
				"name": Str("分组名称"),
			}, "kind", "name"),
			Route: "POST /api/groups",
			Path:  "/api/groups",
		},
		{
			Name:        "update_group",
			Description: "重命名分组。",
			Schema: Object(map[string]any{
				"groupId": Str("分组 ID"),
				"name":    Str("新分组名称"),
			}, "groupId", "name"),
			Route: "PUT /api/groups/{id}",
			Path:  "/api/groups/{groupId}",
		},
		{
			Name:        "delete_group",
			Description: "删除分组（分组内的数据源或收藏会变为未分组）。",
			Schema: Object(map[string]any{
				"groupId": Str("分组 ID"),
			}, "groupId"),
			Route: "DELETE /api/groups/{id}",
			Path:  "/api/groups/{groupId}",
		},

		// ---------- 数据源 ----------
		{
			Name:        "list_connections",
			Description: "列出全部数据源（MySQL / Redis），包含 ID、名称、主机端口、默认库与权限模式（accessMode）。",
			Schema:      Object(map[string]any{}),
			Route:       "GET /api/connections",
			Path:        "/api/connections",
		},
		{
			Name:        "create_connection",
			Description: "新建数据源。MySQL 默认端口 3306、charset utf8mb4；Redis 默认端口 6379、database 为逻辑库序号。accessMode 默认 readonly。",
			Schema:      Object(props(connectionInput, map[string]any{}), "host"),
			Route:       "POST /api/connections",
			Path:        "/api/connections",
		},
		{
			Name:        "update_connection",
			Description: "更新数据源配置（字段同 create_connection；password 留空表示保持原密码，clearPassword=true 可清除密码）。",
			Schema:      Object(props(connectionInput, map[string]any{"connectionId": connParam()}), "connectionId", "host"),
			Route:       "PUT /api/connections/{id}",
			Path:        "/api/connections/{connectionId}",
		},
		{
			Name:        "delete_connection",
			Description: "删除数据源（同时删除其已保存的密码）。",
			Schema:      Object(map[string]any{"connectionId": connParam()}, "connectionId"),
			Route:       "DELETE /api/connections/{id}",
			Path:        "/api/connections/{connectionId}",
		},
		{
			Name:        "test_connection",
			Description: "用给定参数测试数据库连接（不保存），返回版本与耗时。",
			Schema:      Object(props(connectionInput, map[string]any{}), "host"),
			Route:       "POST /api/connections/test",
			Path:        "/api/connections/test",
		},
		{
			Name:        "ping_connection",
			Description: "测试已保存数据源是否可连通。",
			Schema:      Object(map[string]any{"connectionId": connParam()}, "connectionId"),
			Route:       "POST /api/connections/{id}/ping",
			Path:        "/api/connections/{connectionId}/ping",
		},

		// ---------- 数据库 ----------
		{
			Name:        "list_databases",
			Description: "列出数据源下当前账号可访问的数据库（含版本号；MySQL 无权限的库会被过滤，系统库标记 system=true）。",
			Schema:      Object(map[string]any{"connectionId": connParam()}, "connectionId"),
			Route:       "GET /api/connections/{id}/databases",
			Path:        "/api/connections/{connectionId}/databases",
		},
		{
			Name:        "create_database",
			Description: "新建数据库（需要数据源为 admin 模式）。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"name":         Str("数据库名"),
				"charset":      Str("字符集（可空，如 utf8mb4）"),
				"collation":    Str("排序规则（可空，如 utf8mb4_general_ci）"),
			}, "connectionId", "name"),
			Route: "POST /api/connections/{id}/databases",
			Path:  "/api/connections/{connectionId}/databases",
		},
		{
			Name:        "drop_database",
			Description: "删除数据库（不可撤销，需要 admin 模式；禁止删除系统库）。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
			}, "connectionId", "database"),
			Route: "DELETE /api/connections/{id}/databases/{db}",
			Path:  "/api/connections/{connectionId}/databases/{database}?confirm={database}",
		},
		{
			Name:        "database_info",
			Description: "获取数据库信息（字符集、排序规则等）与建库 DDL。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
			}, "connectionId", "database"),
			Route: "GET /api/connections/{id}/databases/{db}/info",
			Path:  "/api/connections/{connectionId}/databases/{database}/info",
		},
		{
			Name:        "list_objects",
			Description: "列出数据库下的全部对象（表与视图），含行数、数据大小、注释等。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
			}, "connectionId", "database"),
			Route: "GET /api/connections/{id}/databases/{db}/objects",
			Path:  "/api/connections/{connectionId}/databases/{database}/objects",
		},
		{
			Name:        "list_tables",
			Description: "列出数据库下的表与视图（与 list_objects 等价）。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
			}, "connectionId", "database"),
			Route: "GET /api/connections/{id}/databases/{db}/tables",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables",
		},

		// ---------- 表结构与 DDL ----------
		{
			Name:        "create_table",
			Description: "在数据库中新建表（需要 admin 模式）。传 preview=true 只返回将执行的 SQL 而不执行。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"name":         Str("表名"),
				"comment":      Str("表注释"),
				"columns":      Array(columnDefSchema(), "字段定义列表"),
				"indexes":      Array(indexDefSchema(), "索引定义列表（可空）"),
				"preview":      Bool("仅预览 SQL 不执行（默认 false）"),
			}, "connectionId", "database", "name", "columns"),
			Route: "POST /api/connections/{id}/databases/{db}/tables",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables",
			Query: []string{"preview"},
		},
		{
			Name:        "get_table_structure",
			Description: "获取表结构：字段、索引、主键、自增列与建表 DDL。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
			}, "connectionId", "database", "table"),
			Route: "GET /api/connections/{id}/databases/{db}/tables/{table}/structure",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/structure",
		},
		{
			Name:        "alter_table",
			Description: "修改表结构（加/改/删字段、加/删索引、重命名表、改注释；需要 admin 模式）。传 preview=true 只返回将执行的 SQL。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"ops":          Array(alterOpSchema(), "变更动作列表"),
				"preview":      Bool("仅预览 SQL 不执行（默认 false）"),
			}, "connectionId", "database", "table", "ops"),
			Route: "POST /api/connections/{id}/databases/{db}/tables/{table}/alter",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/alter",
			Query: []string{"preview"},
		},
		{
			Name:        "drop_table",
			Description: "删除表（不可撤销，需要 admin 模式）。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
			}, "connectionId", "database", "table"),
			Route: "DELETE /api/connections/{id}/databases/{db}/tables/{table}",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}?confirm={table}",
		},

		// ---------- 表数据 CRUD ----------
		{
			Name:        "query_rows",
			Description: "分页查询表数据，支持字段筛选（filters）、全文搜索（search）、排序（sort）。单页最多 500 行。",
			Schema: Object(props(rowsQuery, map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
			}), "connectionId", "database", "table"),
			Route: "POST /api/connections/{id}/databases/{db}/tables/{table}/rows/query",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows/query",
		},
		{
			Name:        "insert_row",
			Description: "向表插入一行（需要 normal 及以上模式）。values 为字段名到单元格输入的映射，例如 {\"name\":{\"set\":true,\"value\":\"张三\"}}。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"values":       cellInputMapSchema(),
			}, "connectionId", "database", "table", "values"),
			Route: "POST /api/connections/{id}/databases/{db}/tables/{table}/rows",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows",
		},
		{
			Name:        "update_row",
			Description: "按原始记录定位并更新一行（需要 normal 及以上模式）。old 用于定位（有主键时传主键字段即可，无主键须传整行原值），changes 为要修改的字段输入。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"old":          FreeObject("定位原始记录：有主键时为主键字段键值，无主键时为整行所有字段原始值"),
				"changes":      cellInputMapSchema(),
			}, "connectionId", "database", "table", "old", "changes"),
			Route: "PUT /api/connections/{id}/databases/{db}/tables/{table}/rows",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows",
		},
		{
			Name:        "delete_rows",
			Description: "删除一行或多行记录（不可撤销，需要 normal 及以上模式）。rows 为原始记录定位对象数组，单次最多 1000 条，任一条未唯一匹配则全部回滚。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"rows":         Array(FreeObject("原始记录定位对象（有主键传主键字段，否则整行原值）"), "要删除的记录列表"),
			}, "connectionId", "database", "table", "rows"),
			Route: "DELETE /api/connections/{id}/databases/{db}/tables/{table}/rows",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows",
		},
		{
			Name:        "duplicate_row",
			Description: "复制一行记录（排除自增列与生成列，需要 normal 及以上模式）。row 为原始记录。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"row":          FreeObject("原始记录（字段名 → 原始值）"),
			}, "connectionId", "database", "table", "row"),
			Route: "POST /api/connections/{id}/databases/{db}/tables/{table}/rows/duplicate",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows/duplicate",
		},
		{
			Name:        "export_table_rows",
			Description: "按当前筛选/排序导出表数据为 CSV（单次最多 50 万行）。传 path 写入本机文件并返回摘要；不传则直接返回 CSV 文本。",
			Schema: Object(mergeRows(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"path":         Str("可选：写入本机的 CSV 目标路径（支持 ~ 开头，缺扩展名自动补 .csv）"),
			}), "connectionId", "database", "table"),
			Route: "POST /api/connections/{id}/databases/{db}/tables/{table}/rows/export",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows/export",
			Raw:   true,
		},
		{
			Name:        "import_csv",
			Description: "把 CSV 导入表（需要 normal 及以上模式，单事务批量写入，任一行失败整体回滚，单次最多 5 万行）。提供 csv 文本或本机 CSV 文件 path（UTF-8）；默认首行为表头并按列名映射字段，空字段写入 NULL。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     dbParam(),
				"table":        tableParam(),
				"csv":          Str("CSV 文本内容（与 path 二选一）"),
				"path":         Str("本机 CSV 文件绝对路径（UTF-8，与 csv 二选一）"),
				"hasHeader":    Bool("首条记录是否为表头（默认 true；false 时按表字段顺序映射，忽略生成列）"),
				"delimiter":    Str("分隔符（默认逗号；支持 \\t、;、| 等单字符）"),
				"emptyAsNull":  Bool("空字段是否写入 NULL（默认 true）"),
			}, "connectionId", "database", "table"),
			Route: "POST /api/connections/{id}/databases/{db}/tables/{table}/rows/import",
			Path:  "/api/connections/{connectionId}/databases/{database}/tables/{table}/rows/import",
		},

		// ---------- SQL 工作台 ----------
		{
			Name:        "execute_sql",
			Description: "在指定数据源与数据库下执行 SQL（支持多语句；受数据源权限模式与 SQL 守卫约束，只读模式仅允许查询，写操作需要 normal 模式，DDL 需要 admin 模式）。最多返回 maxRows 行结果。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"database":     Str("执行 SQL 的默认数据库（可空）"),
				"sql":          Str("要执行的 SQL 文本（可分号分隔多条语句）"),
				"maxRows":      Int("每条查询最多返回行数（1-10000，默认 1000）"),
				"timeoutMs":    Int("超时毫秒（1000-300000，默认 30000）"),
			}, "connectionId", "sql"),
			Route: "POST /api/query",
			Path:  "/api/query",
		},
		{
			Name:        "cancel_query",
			Description: "取消正在执行的 SQL 查询（需要 execute_sql 时传入的 queryId）。",
			Schema:      Object(map[string]any{"queryId": Str("查询 ID")}, "queryId"),
			Route:       "POST /api/query/cancel",
			Path:        "/api/query/cancel",
		},
		{
			Name:        "list_history",
			Description: "列出最近执行过的 SQL 历史（最多 200 条），可按数据源过滤。",
			Schema: Object(map[string]any{
				"connectionId": Str("可选：仅返回该数据源的历史"),
			}),
			Route: "GET /api/history",
			Path:  "/api/history",
			Query: []string{"connectionId"},
		},
		{
			Name:        "clear_history",
			Description: "清空全部 SQL 执行历史（不可撤销）。",
			Schema:      Object(map[string]any{}),
			Route:       "DELETE /api/history",
			Path:        "/api/history",
		},
		{
			Name:        "list_favorites",
			Description: "列出全部 SQL 收藏。",
			Schema:      Object(map[string]any{}),
			Route:       "GET /api/favorites",
			Path:        "/api/favorites",
		},
		{
			Name:        "add_favorite",
			Description: "收藏一条 SQL（title 留空自动取 SQL 首行）。",
			Schema: Object(map[string]any{
				"connectionId": Str("关联数据源 ID（可空）"),
				"database":     Str("关联数据库（可空）"),
				"groupId":      Str("收藏分组 ID（可空）"),
				"title":        Str("标题（可空）"),
				"sql":          Str("SQL 文本"),
			}, "sql"),
			Route: "POST /api/favorites",
			Path:  "/api/favorites",
		},
		{
			Name:        "update_favorite",
			Description: "重命名收藏或移动到其他收藏分组。",
			Schema: Object(map[string]any{
				"favoriteId": Str("收藏 ID"),
				"title":      Str("新标题（可空，留空不修改）"),
				"groupId":    Str("目标收藏分组 ID（可空，留空表示未分组）"),
			}, "favoriteId"),
			Route: "PUT /api/favorites/{id}",
			Path:  "/api/favorites/{favoriteId}",
		},
		{
			Name:        "delete_favorite",
			Description: "删除一条 SQL 收藏。",
			Schema: Object(map[string]any{
				"favoriteId": Str("收藏 ID"),
			}, "favoriteId"),
			Route: "DELETE /api/favorites/{id}",
			Path:  "/api/favorites/{favoriteId}",
		},
		{
			Name:        "export_rows",
			Description: "把二维数据（columns + rows，例如 execute_sql 的查询结果）导出为 CSV 或 XLSX 文件并写入本机 path；path 必填。",
			Schema: Object(map[string]any{
				"format": Enum("文件格式", "csv", "xlsx"),
				"name":   Str("可选：文件名（不含扩展名）"),
				"path":   Str("写入本机的目标路径（支持 ~ 开头；缺扩展名时自动补 .csv/.xlsx）"),
				"columns": Array(map[string]any{
					"type": []string{"string", "object"},
				}, "表头：列名数组，也兼容 execute_sql 返回的 {name,type} 列描述数组（自动取 name）"),
				"rows": map[string]any{
					"type":        "array",
					"description": "二维数组：每行是单元格数组，长度必须与 columns 一致",
				},
			}, "format", "path", "columns", "rows"),
			Route: "POST /api/export",
			Path:  "/api/export",
		},

		// ---------- SQL 文件库（本地 SQLite） ----------
		{
			Name:        "list_sql_files",
			Description: "列出 SQL 文件库（保存在本地 SQLite 的查询文件）中的全部文件元信息，按更新时间倒序。",
			Schema:      Object(map[string]any{}),
			Route:       "GET /api/sql-files",
			Path:        "/api/sql-files",
		},
		{
			Name:        "save_sql_file",
			Description: "把 SQL 文本保存为 SQL 文件库中的新文件（同名忽略大小写不可重复；可放入文件夹，folder 留空为未分组；返回文件 id 与元信息）。",
			Schema: Object(map[string]any{
				"name":    Str("文件名（不能含路径分隔符或控制字符，最长 120 个字符）"),
				"content": Str("SQL 内容（最大 1MB）"),
				"folder":  Str("所属文件夹名称（可选，不允许路径分隔符；留空表示未分组）"),
			}, "name", "content"),
			Route: "POST /api/sql-files",
			Path:  "/api/sql-files",
		},
		{
			Name:        "read_sql_file",
			Description: "读取 SQL 文件库中指定文件的完整内容。",
			Schema: Object(map[string]any{
				"fileId": Str("SQL 文件 ID"),
			}, "fileId"),
			Route: "GET /api/sql-files/{fileId}",
			Path:  "/api/sql-files/{fileId}",
		},
		{
			Name:        "update_sql_file",
			Description: "更新 SQL 文件库中指定文件的内容、重命名或移动到文件夹（name、content、folder 至少传一个；folder 传空串表示移回未分组）。",
			Schema: Object(map[string]any{
				"fileId":  Str("SQL 文件 ID"),
				"name":    Str("新文件名（可选；不可与其他文件重名）"),
				"content": Str("新的 SQL 内容（可选；最大 1MB）"),
				"folder":  Str("目标文件夹名称（可选；空串表示未分组；不存在时会自动创建）"),
			}, "fileId"),
			Route: "PUT /api/sql-files/{fileId}",
			Path:  "/api/sql-files/{fileId}",
		},
		{
			Name:        "rename_sql_folder",
			Description: "重命名 SQL 文件库中的文件夹（同时移动其中全部查询文件；目标文件夹已存在会报错）。",
			Schema: Object(map[string]any{
				"folder": Str("原文件夹名称"),
				"name":   Str("新文件夹名称"),
			}, "folder", "name"),
			Route: "PUT /api/sql-files/folders/{folder}",
			Path:  "/api/sql-files/folders/{folder}",
		},
		{
			Name:        "delete_sql_folder",
			Description: "删除 SQL 文件库中的文件夹：只把其中的查询文件移回未分组，不删除查询本身。",
			Schema: Object(map[string]any{
				"folder": Str("文件夹名称"),
			}, "folder"),
			Route: "DELETE /api/sql-files/folders/{folder}",
			Path:  "/api/sql-files/folders/{folder}",
		},

		// ---------- Redis ----------
		{
			Name:        "redis_exec",
			Description: "在 Redis 数据源上执行命令（args 为参数数组，如 [\"GET\",\"key\"]；或 command 为命令行文本）。受 Redis 命令白名单与数据源权限模式约束。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"db":           Str("逻辑库序号（默认数据源配置的库）"),
				"args":         StrArray("命令与参数数组，优先级高于 command"),
				"command":      Str("Redis 命令行文本（如 GET mykey）"),
				"queryId":      Str("可选：用于取消的查询 ID"),
				"timeoutMs":    Int("超时毫秒（可空）"),
			}, "connectionId"),
			Route: "POST /api/redis/exec",
			Path:  "/api/redis/exec",
		},
		{
			Name:        "redis_scan_keys",
			Description: "按 pattern 扫描 Redis 键（SCAN，单次最多 200 条，返回游标用于翻页）。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"db":           Str("逻辑库序号（字符串）"),
				"pattern":      Str("匹配模式，默认 *"),
				"cursor":       Str("游标，默认 0"),
				"count":        Int("每次扫描数量，默认 200"),
			}, "connectionId", "db"),
			Route: "GET /api/redis/keys",
			Path:  "/api/redis/keys",
			Query: []string{"connectionId", "db", "pattern", "cursor", "count"},
		},
		{
			Name:        "redis_get_key",
			Description: "读取 Redis 键详情（类型、TTL、以及按类型解析后的值）。",
			Schema: Object(map[string]any{
				"connectionId": connParam(),
				"db":           Str("逻辑库序号（字符串）"),
				"key":          Str("键名"),
			}, "connectionId", "db", "key"),
			Route: "GET /api/redis/key",
			Path:  "/api/redis/key",
			Query: []string{"connectionId", "db", "key"},
		},
	}
	return tools
}

func mergeRows(base map[string]any) map[string]any {
	return props(rowsQueryProps(), base)
}
