package diagnostics

import (
	"fmt"
	"strings"

	"git.y9i.net/tools/diagbot/internal/domain"
)

func AnalyzeEvidence(parsed domain.ParseResult, result QueryResult) (string, []string, []string) {
	if result.LineCount == 0 {
		return "未找到匹配日志", []string{
				"在当前时间窗口和检索条件下没有匹配到日志片段",
			}, []string{
				"扩大时间范围后重试",
				"确认 environment 和 identifier 是否正确",
				"检查目标主机和日志路径映射是否完整",
			}
	}

	errorCount := 0
	timeoutCount := 0
	panicCount := 0
	for _, line := range result.SampleLines {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "error") || strings.Contains(lower, "exception") {
			errorCount++
		}
		if strings.Contains(lower, "timeout") {
			timeoutCount++
		}
		if strings.Contains(lower, "panic") || strings.Contains(lower, "fatal") {
			panicCount++
		}
	}

	findings := make([]string, 0, 4)
	if errorCount > 0 {
		findings = append(findings, fmt.Sprintf("样本日志中有 %d 条包含 error/exception 关键词", errorCount))
	}
	if timeoutCount > 0 {
		findings = append(findings, fmt.Sprintf("样本日志中有 %d 条包含 timeout 关键词", timeoutCount))
	}
	if panicCount > 0 {
		findings = append(findings, fmt.Sprintf("样本日志中有 %d 条包含 panic/fatal 关键词", panicCount))
	}
	if identifier := strings.TrimSpace(parsed.Fields.IdentifierValue); identifier != "" {
		findings = append(findings, "检索已命中 issue 提供的标识符 `"+identifier+"`")
	}
	if len(findings) == 0 {
		findings = append(findings, "已抓到日志样本，但样本中没有明显的 error/timeout/panic 关键词")
	}

	nextSteps := []string{
		"结合样本中的主机名和时间继续扩大检索范围",
		"如果问题在 prod，进入脱敏和审批后的更深层日志分析",
	}
	if timeoutCount > 0 {
		nextSteps = append([]string{"优先排查下游依赖或网络超时链路"}, nextSteps...)
	}
	if panicCount > 0 {
		nextSteps = append([]string{"优先查看 panic 前后的堆栈和发布变更"}, nextSteps...)
	}

	summary := "已抓到可疑日志样本"
	if errorCount > 0 || timeoutCount > 0 || panicCount > 0 {
		summary = "已抓到包含异常关键词的日志样本"
	}
	return summary, findings, nextSteps
}
