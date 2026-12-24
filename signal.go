package main

// Project a small set of execution notices. Never keep the item, its output,
// command arguments, message text, or the model's internal work.
func protocolSignal(method string, params Row) string {
	switch method {
	case "turn/started":
		return "received"
	case "item/started", "item/completed":
		item, _ := params["item"].(map[string]any)
		switch item["type"] {
		case "fileChange":
			if method == "item/started" {
				return "editing"
			}
		case "commandExecution", "mcpToolCall":
			if method == "item/started" {
				return "working"
			}
		default:
			return ""
		}
		return "activity"
	case "item/commandExecution/outputDelta", "item/fileChange/outputDelta":
		return "activity"
	}
	return ""
}
