package helps

import (
	"bytes"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/clienterror"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/util"
)

// ClaudeStreamPreamble holds only replay-safe events. The first real output,
// unknown event or buffer limit permanently commits the stream.
type ClaudeStreamPreamble struct {
	Match   func(error) bool
	pending [][]byte
	size    int
}

// Forward takes ownership of a complete event. A matching error must reach the
// manager as an error before any payload, including the error event itself.
func (p *ClaudeStreamPreamble) Forward(event, data []byte, streamErr error, send func([]byte) bool) bool {
	if p.Match == nil {
		return send(event)
	}
	if streamErr == nil && len(p.pending) < 128 && p.size+len(event) <= 256<<10 && claudeEmptyEvent(event, data) {
		p.pending = append(p.pending, event)
		p.size += len(event)
		return true
	}
	if streamErr != nil && !clienterror.IsClaudePolicyRefusalError(streamErr) && p.Match(streamErr) {
		p.Match = nil
		p.pending = nil
		return true
	}
	return p.Release(send) && send(event)
}

func (p *ClaudeStreamPreamble) Release(send func([]byte) bool) bool {
	p.Match = nil
	for _, event := range p.pending {
		if !send(event) {
			return false
		}
	}
	p.pending = nil
	return true
}

func claudeEmptyEvent(event, data []byte) bool {
	if len(data) == 0 {
		for line := range bytes.SplitSeq(event, []byte("\n")) {
			if line = bytes.TrimSpace(line); len(line) > 0 && line[0] != ':' {
				return false
			}
		}
		return true
	}
	root := util.ParseGJSONBytesNoCopy(data)
	switch root.Get("type").String() {
	case "ping", "content_block_stop":
		return true
	case "message_start":
		content := root.Get("message.content")
		return !content.Exists() || content.Raw == "null" || content.IsArray() && content.Get("#").Int() == 0
	case "content_block_start":
		block := root.Get("content_block")
		switch block.Get("type").String() {
		case "text":
			return block.Get("text").String() == ""
		case "thinking":
			return block.Get("thinking").String() == "" && block.Get("signature").String() == ""
		}
	case "content_block_delta":
		delta := root.Get("delta")
		switch delta.Get("type").String() {
		case "text_delta":
			return delta.Get("text").String() == ""
		case "thinking_delta":
			return delta.Get("thinking").String() == ""
		}
	}
	return false
}
