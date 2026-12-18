package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"dedao-learn/internal/db"
)

func TestMCPTopicAndMentalModelReadOnlyTools(t *testing.T) {
	dir := t.TempDir()
	d, err := db.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	srv, err := New(dir, d, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	topic, err := d.CreateStudyTopic("长期主义研究", "复利与耐心")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddStudyTopicSource(db.StudyTopicSource{TopicID: topic.ID, SourceKind: "note", Snippet: "复利需要时间"}); err != nil {
		t.Fatal(err)
	}
	doc := "# 长期主义\n核心认知：时间是朋友"
	if _, err := d.UpdateStudyTopic(topic.ID, db.StudyTopicPatch{LivingDoc: &doc}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateMentalModel(db.MentalModel{Name: "复利效应", Category: "投资", Summary: "收益再投资带来指数增长"}); err != nil {
		t.Fatal(err)
	}

	call := func(name string, args map[string]any) string {
		raw, _ := json.Marshal(map[string]any{"name": name, "arguments": args})
		resp := srv.HandleJSONRPC(rpcRequest{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: raw})
		res := resp["result"].(map[string]any)
		text := res["content"].([]map[string]any)[0]["text"].(string)
		if res["isError"] == true {
			t.Fatalf("%s error: %s", name, text)
		}
		return text
	}
	if out := call("list_topics", map[string]any{}); !strings.Contains(out, "长期主义研究") || !strings.Contains(out, topic.ID) {
		t.Fatalf("list_topics missing topic: %s", out)
	}
	if out := call("get_topic", map[string]any{"id": topic.ID}); !strings.Contains(out, "时间是朋友") || !strings.Contains(out, "复利需要时间") {
		t.Fatalf("get_topic missing living doc / sources: %s", out)
	}
	if out := call("list_mental_models", map[string]any{"query": "复利"}); !strings.Contains(out, "复利效应") {
		t.Fatalf("list_mental_models missing model: %s", out)
	}
	// get_topic 缺参数报错
	raw, _ := json.Marshal(map[string]any{"name": "get_topic", "arguments": map[string]any{}})
	resp := srv.HandleJSONRPC(rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/call", Params: raw})
	if resp["result"].(map[string]any)["isError"] != true {
		t.Fatalf("get_topic without id should error")
	}
	// 只读红线：工具列表不含任何写入类工具
	for _, tool := range ToolsSchema() {
		for _, bad := range []string{"create", "delete", "update", "write", "add_"} {
			if strings.Contains(tool.Name, bad) {
				t.Fatalf("MCP must stay read-only, found %s", tool.Name)
			}
		}
	}
}
