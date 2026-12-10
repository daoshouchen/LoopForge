package repo

// Real-MySQL-family test for the built-in backend LOOP upgrade migration
// migrations/057_generic_backend_prototype_node.sql, mirroring the 044 test
// (TestMySQLProductReviewReworkMigrationKeepsCustomizedTemplates): it plays
// every preimage that matters against a disposable database instead of trusting
// a JSON-function simulation, so the stock-template upgrade path, idempotency
// and the customised-template guards are exercised on a real JSON engine.
//
// MySQL (the Compose default, mysql:8.4) runs the migration file verbatim.
// MariaDB lacks MySQL's CAST('…' AS JSON), so the test auto-transpiles the same
// file to JSON_QUERY('…','$') — the identical JSON path chain — after detecting
// the server. All assertions compare JSON values in SQL (JSON_EQUALS), keeping
// the test free of serialisation artefacts.
//
// It runs only when AGENTFLOW_PROTOTYPE_MIGRATION_TEST_DSN points at an empty,
// disposable MySQL/MariaDB database. CI does not set the DSN, so the test is
// skipped there; run it manually or in a migration-focused job with a
// throwaway database.

import (
	"database/sql"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func mysqlUnescape(s string) string {
	var b strings.Builder
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		if c == '\'' {
			if i+1 < len(r) && r[i+1] == '\'' {
				b.WriteRune('\'')
				i++
			} else {
				b.WriteRune('\'')
			}
			continue
		}
		if c == '\\' && i+1 < len(r) {
			i++
			switch r[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '0':
				b.WriteByte(0)
			default:
				b.WriteRune(r[i])
			}
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

func parseJSONLiteral(t *testing.T, lit string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(mysqlUnescape(lit)), &v); err != nil {
		t.Fatalf("JSON literal %q does not parse: %v", firstBytes(lit), err)
	}
	return v
}

func firstBytes(s string) string {
	if len(s) > 120 {
		return s[:120] + "..."
	}
	return s
}

// readMigration057 extracts, from migrations/057_…sql, the guard arrays
// (@lf_057_nodes / @lf_057_edges) and the three added JSON literals (prototype
// node, e-7 edge, prototype role), decoded from their SQL string literals.
// It also returns the decoded node/edge ARRAY TEXT verbatim so a preimage can
// be rebuilt with the exact factory key order (MariaDB's JSON equality is
// order-sensitive, MySQL's is not).
func readMigration057(t *testing.T) (nodes, edges []any, nodesRaw, edgesRaw string, protoNode, protoEdge, protoAgent any) {
	t.Helper()
	raw, err := os.ReadFile("../../migrations/057_generic_backend_prototype_node.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(raw)
	lit := regexp.MustCompile(`SET @lf_057_nodes = '((?:[^'\\]|\\.|'')*)';`).FindStringSubmatch(sql)
	if lit == nil {
		t.Fatal("cannot find @lf_057_nodes literal in migration 057")
	}
	nodesRaw = mysqlUnescape(lit[1])
	nn := parseJSONLiteral(t, lit[1])
	arr, ok := nn.([]any)
	if !ok {
		t.Fatalf("@lf_057_nodes is not a JSON array")
	}
	nodes = arr
	litE := regexp.MustCompile(`SET @lf_057_edges = '((?:[^'\\]|\\.|'')*)';`).FindStringSubmatch(sql)
	if litE == nil {
		t.Fatal("cannot find @lf_057_edges literal in migration 057")
	}
	edgesRaw = mysqlUnescape(litE[1])
	ee := parseJSONLiteral(t, litE[1])
	earr, ok := ee.([]any)
	if !ok {
		t.Fatalf("@lf_057_edges is not a JSON array")
	}
	edges = earr
	casts := regexp.MustCompile(`CAST\('((?:[^'\\]|\\.|'')*)' AS JSON\)`).FindAllStringSubmatch(sql, -1)
	if len(casts) != 3 {
		t.Fatalf("expected 3 CAST JSON literals in migration 057, got %d", len(casts))
	}
	protoNode = parseJSONLiteral(t, casts[0][1])
	protoEdge = parseJSONLiteral(t, casts[1][1])
	protoAgent = parseJSONLiteral(t, casts[2][1])
	return nodes, edges, nodesRaw, edgesRaw, protoNode, protoEdge, protoAgent
}

// transpileMigrationForMariaDB mirrors MySQL's CAST('…' AS JSON) with MariaDB's
// JSON_QUERY('…','$'), keeping the same JSON path chain and guards.
func transpileMigrationForMariaDB(sql string) string {
	re := regexp.MustCompile(`CAST\('((?:[^'\\]|\\.|'')*)' AS JSON\)`)
	sql = re.ReplaceAllString(sql, `JSON_QUERY('$1', '$')`)
	re2 := regexp.MustCompile(`CAST\(REPLACE\((@lf_057_nodes|@lf_057_edges), '__template__', id\) AS JSON\)`)
	sql = re2.ReplaceAllString(sql, `JSON_QUERY(REPLACE($1, '__template__', id), '$')`)
	return sql
}

func TestMySQLBackendPrototypeMigration(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_PROTOTYPE_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty, disposable MySQL database (set AGENTFLOW_PROTOTYPE_MIGRATION_TEST_DSN)")
	}
	config, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.MultiStatements = true
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var tables int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if config.DBName == "" || tables != 0 {
		t.Fatal("requires an empty, disposable MySQL database")
	}
	var version string
	if err := conn.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil {
		t.Fatal(err)
	}
	isMariaDB := strings.Contains(strings.ToLower(version), "mariadb")
	// Use the table collation the engine's `SET NAMES utf8mb4` session produces,
	// so the migration's REPLACE(@var, '__template__', id) does not hit a
	// cross-collation error. This mirrors the Compose deployment, where the
	// MySQL 8.4 database, its tables and the SET NAMES session all share the
	// server's default utf8mb4 collation (the identical REPLACE pattern already
	// replays in production via migration 033).
	collation := "utf8mb4_0900_ai_ci"
	if isMariaDB {
		collation = "utf8mb4_general_ci"
	}
	if _, err := conn.ExecContext(ctx, `CREATE TABLE generic_templates (
  id VARCHAR(64) PRIMARY KEY, name VARCHAR(255), payload JSON NOT NULL, updated_at DATETIME(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=`+collation); err != nil {
		t.Fatal(err)
	}

	migrationBytes, err := os.ReadFile("../../migrations/057_generic_backend_prototype_node.sql")
	if err != nil {
		t.Fatal(err)
	}
	migration := string(migrationBytes)
	if isMariaDB {
		migration = transpileMigrationForMariaDB(migration)
		t.Logf("server %s: transpiled CAST(… AS JSON) to JSON_QUERY for MariaDB", version)
	}

	nodes, edges, nodesRaw, edgesRaw, protoNode, protoEdge, protoAgent := readMigration057(t)
	seedPayload := decodeSeedPayload(t)
	seedWorkflow := seedPayload["Workflow"].(map[string]any)
	seedNodes := seedWorkflow["nodes"].([]any)
	seedAgents := seedPayload["Agents"].([]any)

	var prototypeFromSeed map[string]any
	var preimageNodes []any
	for _, n := range seedNodes {
		nn := n.(map[string]any)
		if nn["id"] == "prototype" {
			prototypeFromSeed = nn
		} else {
			preimageNodes = append(preimageNodes, nn)
		}
	}
	if prototypeFromSeed == nil {
		t.Fatal("seed backend payload did not contain a prototype node to exclude")
	}
	if !equalJSON(protoNode, prototypeFromSeed) {
		t.Fatalf("migration prototype node literal != seed prototype node: %v", protoNode)
	}
	if !equalJSON(protoEdge, map[string]any{"id": "e-7", "source": "prototype", "target": "implement", "when": "success"}) {
		t.Fatalf("migration e-7 literal is wrong: %v", protoEdge)
	}
	var prototypeAgentFromSeed map[string]any
	var preimageAgents []any
	for _, a := range seedAgents {
		aa := a.(map[string]any)
		if aa["id"] == "generic-backend-delivery-prototype" {
			prototypeAgentFromSeed = aa
		} else {
			preimageAgents = append(preimageAgents, aa)
		}
	}
	if prototypeAgentFromSeed == nil {
		t.Fatal("seed backend payload did not contain the prototype role to exclude")
	}
	if !equalJSON(protoAgent, prototypeAgentFromSeed) {
		t.Fatal("migration prototype role literal != seed prototype role")
	}

	// Preimage = old graph (guards' arrays with the template id substituted, and
	// with the node/edge key order preserved from the literal so MariaDB's
	// order-sensitive JSON equality matches) plus the original 7 roles. It
	// reproduces the shipped pre-upgrade factory row's structure.
	nodesText := strings.ReplaceAll(nodesRaw, "__template__", "generic-backend-delivery")
	preimage := map[string]any{
		"Workflow": map[string]any{"id": "generic-backend-delivery", "name": "通用后端交付 LOOP", "revision": 1},
		"Agents":   preimageAgents,
	}
	preimage["Workflow"].(map[string]any)["nodes"] = json.RawMessage(nodesText)
	preimage["Workflow"].(map[string]any)["edges"] = json.RawMessage(edgesRaw)
	preimageJSON, err := json.Marshal(preimage)
	if err != nil {
		t.Fatal(err)
	}
	seedJSON, err := json.Marshal(seedPayload)
	if err != nil {
		t.Fatal(err)
	}

	insertRow := func(id string, payload string) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, "INSERT INTO generic_templates (id,payload) VALUES ('"+id+"',?)", payload); err != nil {
			t.Fatal(err)
		}
	}
	clearRows := func() {
		t.Helper()
		if _, err := conn.ExecContext(ctx, "DELETE FROM generic_templates"); err != nil {
			t.Fatal(err)
		}
	}
	// __seed__ holds the shipped post-upgrade payload as the semantic oracle.
	insertRow("__seed__", string(seedJSON))

	// assertEquals: JSON_EQUALS between two rows/paths, in-engine.
	assertEquals := func(idA, pathA string, idB, pathB string) bool {
		t.Helper()
		var n int
		err := conn.QueryRowContext(ctx,
			"SELECT JSON_EQUALS(JSON_EXTRACT(payload,'"+pathA+"'), (SELECT JSON_EXTRACT(payload,'"+pathB+"') FROM generic_templates WHERE id='"+idB+"')) FROM generic_templates WHERE id='"+idA+"'").
			Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	payloadEquals := func(idA string, idB string) bool {
		t.Helper()
		var n int
		if err := conn.QueryRowContext(ctx,
			"SELECT JSON_EQUALS(p.payload, s.payload) FROM generic_templates p JOIN generic_templates s ON s.id='"+idB+"' WHERE p.id='"+idA+"'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	jsonPath := func(id, path string) string {
		t.Helper()
		var s sql.NullString
		if err := conn.QueryRowContext(ctx, "SELECT JSON_UNQUOTE(JSON_EXTRACT(payload,'"+path+"')) FROM generic_templates WHERE id='"+id+"'").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s.String
	}
	apply := func() {
		t.Helper()
		if _, err := conn.ExecContext(ctx, migration); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Stock (unmodified) template is upgraded and matches the shipped seed.
	clearRows()
	insertRow("__seed__", string(seedJSON))
	insertRow("generic-backend-delivery", string(preimageJSON))
	apply()
	for _, field := range []string{"$.Workflow.nodes", "$.Workflow.edges"} {
		if !assertEquals("generic-backend-delivery", field, "__seed__", field) {
			t.Fatalf("upgraded stock template %s != new seed %s (migration did not apply or drifted)", field, field)
		}
	}
	// Agents: MariaDB 10.11's JSON_EQUALS returns NULL for some long scalar
	// strings pulled out of a document, so on MariaDB assert the shape (8 roles
	// incl. the prototype role) and rely on the in-memory equality check above
	// that compared the migration's role literal byte-for-byte with the seed.
	// MySQL compares JSON_EQUALS on the whole array, which is the deployment
	// target and the stronger check.
	if isMariaDB {
		var n int
		if err := conn.QueryRowContext(ctx, "SELECT JSON_LENGTH(payload,'$.Agents') FROM generic_templates WHERE id='generic-backend-delivery'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 8 {
			t.Fatalf("upgraded stock template Agents length = %d, want 8", n)
		}
		if !assertEquals("generic-backend-delivery", "$.Agents[*].id", "__seed__", "$.Agents[*].id") {
			t.Fatalf("upgraded stock template Agent ids != new seed Agent ids")
		}
	} else if !assertEquals("generic-backend-delivery", "$.Agents", "__seed__", "$.Agents") {
		t.Fatalf("upgraded stock template $.Agents != new seed $.Agents")
	}
	if got := jsonPath("generic-backend-delivery", "$.Workflow.nodes[2].id"); got != "prototype" {
		t.Fatalf("upgraded nodes[2].id = %q, want prototype", got)
	}
	if got := jsonPath("generic-backend-delivery", "$.Workflow.edges[1].target"); got != "prototype" {
		t.Fatalf("upgraded e-1 target = %q, want prototype", got)
	}
	if got := jsonPath("generic-backend-delivery", "$.Workflow.revision"); got != "2" {
		t.Fatalf("upgraded revision = %q, want 2", got)
	}
	if got := jsonPath("generic-backend-delivery", "$.Workflow.browserVerification"); got != "true" {
		t.Fatalf("upgraded browserVerification = %q, want true", got)
	}

	// 2. Re-applying the migration to the upgraded row changes nothing.
	apply()
	if !assertEquals("generic-backend-delivery", "$.Workflow.nodes", "__seed__", "$.Workflow.nodes") {
		t.Fatal("second apply to upgraded row corrupted the payload")
	}
	if got := jsonPath("generic-backend-delivery", "$.Workflow.nodes[2].id"); got != "prototype" {
		t.Fatalf("second apply removed the prototype node (id=%q)", got)
	}

	// 3. Customised templates are left alone (the migration matches 0 rows).
	custom := func(mutate func(map[string]any)) []byte {
		t.Helper()
		var c map[string]any
		raw, _ := json.Marshal(preimage)
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		mutate(c)
		b, _ := json.Marshal(c)
		return b
	}
	scenarios := []struct {
		name string
		mk   func(map[string]any)
	}{
		{"edited e-1 target", func(m map[string]any) {
			m["Workflow"].(map[string]any)["edges"].([]any)[1].(map[string]any)["target"] = "review"
		}},
		{"edited node position", func(m map[string]any) {
			m["Workflow"].(map[string]any)["nodes"].([]any)[1].(map[string]any)["position"] = map[string]any{"x": 350, "y": 150}
		}},
		{"added custom node", func(m map[string]any) {
			m["Workflow"].(map[string]any)["nodes"] = append(m["Workflow"].(map[string]any)["nodes"].([]any), map[string]any{"id": "custom", "type": "agent"})
		}},
		{"added custom edge", func(m map[string]any) {
			m["Workflow"].(map[string]any)["edges"] = append(m["Workflow"].(map[string]any)["edges"].([]any), map[string]any{"id": "e-x", "source": "implement", "target": "review", "when": "success"})
		}},
		{"prototype role already present", func(m map[string]any) {
			m["Agents"] = append(m["Agents"].([]any), map[string]any{"id": "generic-backend-delivery-prototype", "prompt": "x"})
		}},
	}
	for _, sc := range scenarios {
		clearRows()
		insertRow("__seed__", string(seedJSON))
		insertRow("generic-backend-delivery", string(custom(sc.mk)))
		apply()
		if payloadEquals("generic-backend-delivery", "__seed__") {
			t.Fatalf("customised template (%s) was wrongly upgraded by the migration", sc.name)
		}
	}

	// 4. Other built-in templates are never targeted.
	var otherNodes []any
	for _, n := range nodes {
		nn := n.(map[string]any)
		if aid, ok := nn["agentId"].(string); ok {
			nn["agentId"] = strings.ReplaceAll(aid, "__template__", "issue-fix-production")
		}
		otherNodes = append(otherNodes, nn)
	}
	other := map[string]any{"Workflow": map[string]any{"id": "issue-fix-production", "nodes": otherNodes, "edges": edges}, "Agents": preimageAgents}
	otherJSON, _ := json.Marshal(other)
	clearRows()
	insertRow("issue-fix-production", string(otherJSON))
	apply()
	var n int
	if err := conn.QueryRowContext(ctx, "SELECT JSON_LENGTH(payload, '$.Workflow.nodes') FROM generic_templates WHERE id='issue-fix-production'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 8 {
		t.Fatalf("non-target template node count = %d, want 8 (untouched)", n)
	}
}

func equalJSON(a, b any) bool {
	aj, _ := json.Marshal(a)
	bj, _ := json.Marshal(b)
	var av, bv any
	if err := json.Unmarshal(aj, &av); err != nil {
		return false
	}
	if err := json.Unmarshal(bj, &bv); err != nil {
		return false
	}
	return jsonEqual(av, bv)
}

func jsonEqual(a, b any) bool {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, v := range av {
			if !jsonEqual(v, bv[k]) {
				return false
			}
		}
		return true
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !jsonEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case float64:
		bv, ok := b.(float64)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case nil:
		return b == nil
	default:
		return a == b
	}
}

// decodeSeedPayload locates the generic-backend-delivery row in the seed file
// and returns its decoded payload object. It is a straightforward MySQL string
// literal scanner: fields (id, name, payload) are single-quoted, ” is a literal
// quote, backslash escapes are active and a comma (outside strings) ends a field.
func decodeSeedPayload(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../migrations/seed/001_public_catalog.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, ln := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(ln), "INSERT IGNORE INTO generic_templates") ||
			!strings.Contains(ln, "'generic-backend-delivery'") {
			continue
		}
		p := strings.Index(ln, "VALUES") + len("VALUES")
		var fields []string
		var buf []rune
		inStr := false
		r := []rune(ln)
		for i := p + 1; i < len(r) && len(fields) < 3; i++ {
			c := r[i]
			if !inStr {
				switch c {
				case '\'':
					inStr = true
					buf = nil
				case ',':
					fields = append(fields, string(buf))
					inStr = false
					buf = nil
				}
				continue
			}
			switch {
			case c == '\\' && i+1 < len(r):
				buf = append(buf, c, r[i+1])
				i++
			case c == '\'' && i+1 < len(r) && r[i+1] == '\'':
				buf = append(buf, '\'')
				i++
			case c == '\'':
				inStr = false // field closes; the ',' outside strings closes it into fields
			default:
				buf = append(buf, c)
			}
		}
		if len(fields) < 3 {
			t.Fatal("cannot parse seed payload row for generic-backend-delivery")
		}
		payload := mysqlUnescape(fields[2])
		var v map[string]any
		if err := json.Unmarshal([]byte(payload), &v); err != nil {
			t.Fatalf("seed payload JSON parse error: %v", err)
		}
		return v
	}
	t.Fatal("generic-backend-delivery row not found in seed file")
	return nil
}
