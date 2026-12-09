package project_test

import (
	"slices"
	"testing"

	"github.com/go-jimu/jimu/internal/project"
)

const tolerantSchema = "-- Header comment for the file.\n" +
	"\n" +
	"-- Owner: order\n" +
	"-- The Order Aggregate; it's \"quoted\" here.\n" +
	"CREATE TABLE IF NOT EXISTS `shop`.`order` (\n" +
	"  `id` varchar(36) NOT NULL COMMENT 'Order ID; it''s a UUIDv7',\n" +
	"  `note` varchar(64) NOT NULL DEFAULT 'a\\'b, (c)' COMMENT \"Free text\",\n" +
	"  `total` decimal(12,2) GENERATED ALWAYS AS (`price` * `qty`) STORED COMMENT 'Derived total',\n" +
	"  `price` bigint NOT NULL COMMENT 'Unit price',\n" +
	"  `qty` int NOT NULL COMMENT 'Quantity',\n" +
	"  /* a block comment, with a comma */\n" +
	"  `created_at` bigint NOT NULL COMMENT 'Creation time', -- trailing note\n" +
	"  PRIMARY KEY (`id`, `created_at`),\n" +
	"  UNIQUE KEY `uniq_note` (`note`(16)),\n" +
	"  KEY `idx_price` (`price` DESC, `qty`),\n" +
	"  INDEX idx_total ((`price` * `qty`)),\n" +
	"  CONSTRAINT `chk_qty` CHECK (`qty` > 0)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Orders, by month'\n" +
	"PARTITION BY RANGE (`created_at`) (\n" +
	"  PARTITION p0 VALUES LESS THAN (100) COMMENT 'first',\n" +
	"  PARTITION p1 VALUES LESS THAN MAXVALUE\n" +
	");\n" +
	"\n" +
	"# Role: ignored, a hash comment is not an annotation block\n" +
	"-- Owner: order\n" +
	"-- Role: projection\n" +
	"create table order_daily (day date not null, n bigint not null) engine=InnoDB;\n" +
	"\n" +
	"CREATE DEFINER=`root`@`%` TRIGGER `order_touch` BEFORE INSERT ON `order` FOR EACH ROW SET NEW.qty = 1;\n" +
	"CREATE OR REPLACE VIEW v AS SELECT 1;\n"

func TestParseSchemaToleratesClausesItDoesNotModel(t *testing.T) {
	s := project.ParseSchema("schema.sql", []byte(tolerantSchema))
	if s.Err != nil {
		t.Fatalf("ParseSchema error: %v", s.Err)
	}
	if len(s.Tables) != 2 {
		t.Fatalf("tables = %+v, want order and order_daily", s.Tables)
	}
	order := s.Tables[0]
	if order.Name != "order" || order.Line != 5 || order.Owner != "order" || order.OwnerLine != 3 || order.Role != "" {
		t.Errorf("order table = name %q line %d owner %q at %d role %q", order.Name, order.Line, order.Owner, order.OwnerLine, order.Role)
	}
	if !order.Comment || order.Engine != "innodb" || order.Collation != "utf8mb4_unicode_ci" {
		t.Errorf("order options = comment %v engine %q collation %q", order.Comment, order.Engine, order.Collation)
	}
	var names, commented []string
	for _, c := range order.Columns {
		names = append(names, c.Name+" "+c.Type)
		if c.Comment {
			commented = append(commented, c.Name)
		}
	}
	wantCols := []string{"id varchar", "note varchar", "total decimal", "price bigint", "qty int", "created_at bigint"}
	if !slices.Equal(names, wantCols) || len(commented) != len(wantCols) {
		t.Errorf("columns = %q commented %q, want %q all commented", names, commented, wantCols)
	}
	if order.Columns[5].Line != 12 {
		t.Errorf("created_at line = %d, want 12", order.Columns[5].Line)
	}
	var idx []string
	for _, i := range order.Indexes {
		idx = append(idx, string(i.Kind)+" "+i.Name+" "+joinCols(i.Columns))
	}
	wantIdx := []string{"primary  id,created_at", "unique uniq_note note", "key idx_price price,qty", "key idx_total "}
	if !slices.Equal(idx, wantIdx) {
		t.Errorf("indexes = %q, want %q", idx, wantIdx)
	}
	daily := s.Tables[1]
	if daily.Name != "order_daily" || daily.Role != "projection" || daily.Owner != "order" || daily.Comment || len(daily.Columns) != 2 || daily.Columns[0].Comment {
		t.Errorf("order_daily = %+v", daily)
	}
	var kinds []string
	for _, st := range s.Statements {
		kinds = append(kinds, st.Kind)
	}
	if want := []string{"TABLE", "TABLE", "TRIGGER", "VIEW"}; !slices.Equal(kinds, want) {
		t.Errorf("statement kinds = %q, want %q", kinds, want)
	}
}

func TestParseSchemaFindsForeignKeysAndColumnReferences(t *testing.T) {
	s := project.ParseSchema("schema.sql", []byte("CREATE TABLE `payment` (\n"+
		"  `id` varchar(36) NOT NULL COMMENT 'ID',\n"+
		"  `account_id` varchar(36) NOT NULL REFERENCES `account` (`id`),\n"+
		"  CONSTRAINT `fk_payment_account` FOREIGN KEY (`account_id`) REFERENCES `account` (`id`)\n"+
		");\n"))
	if len(s.Tables) != 1 {
		t.Fatalf("tables = %+v", s.Tables)
	}
	if got := s.Tables[0].ForeignKeys; !slices.Equal(got, []int{3, 4}) {
		t.Errorf("foreign key lines = %v, want [3 4]", got)
	}
}

func TestParseSchemaReportsUnterminatedText(t *testing.T) {
	s := project.ParseSchema("schema.sql", []byte("CREATE TABLE t (\n  a int COMMENT 'open\n);\n"))
	if s.Err == nil {
		t.Fatal("an unterminated string is a parse error")
	}
}

func TestParsePatchSplitsSegmentsAtIntent(t *testing.T) {
	p := project.ParsePatch("p.sql", []byte("-- Patches for the order release.\n"+
		"-- Intent: orders carry a note.\n"+
		"-- Compatibility: the column has a default.\n"+
		"-- Reversal: ALTER TABLE `order` DROP COLUMN `note`;\n"+
		"ALTER TABLE `order` ADD COLUMN `note` varchar(64) NOT NULL DEFAULT '' COMMENT 'Note';\n"+
		"\n"+
		"-- Intent: orders carry a tag.\n"+
		"ALTER TABLE `order` ADD COLUMN `tag` varchar(8) NOT NULL DEFAULT '' COMMENT 'Tag';\n"))
	if p.Err != nil {
		t.Fatal(p.Err)
	}
	want := []project.Segment{
		{Line: 2, Intent: true, Compatibility: true, Reversal: true, Statements: 1},
		{Line: 7, Intent: true, Statements: 1},
	}
	if !slices.Equal(p.Segments, want) {
		t.Errorf("segments = %+v, want %+v", p.Segments, want)
	}
	loose := project.ParsePatch("p.sql", []byte("ALTER TABLE t ADD COLUMN c int;\n-- Intent: later.\n"))
	if len(loose.Segments) != 2 || loose.Segments[0].Intent || loose.Segments[0].Line != 1 {
		t.Errorf("statements before the first Intent form a segment without headers, got %+v", loose.Segments)
	}
}

func joinCols(cols []string) string {
	out := ""
	for i, c := range cols {
		if i > 0 {
			out += ","
		}
		out += c
	}
	return out
}
