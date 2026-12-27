package main

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestHelpContentBilingual(t *testing.T) {
	for _, tc := range []struct {
		lang     langCode
		title    string
		keywords []string
	}{
		{
			lang:  langZH,
			title: "Tela-EasyUI 使用帮助",
			keywords: []string{
				"概述", "生成 10 秒钟视频小于 10 分钟", "20 系列", "3060 8G", "CUDA 13.x",
				"1  生成图片", "2  参考生成视频", "3  首尾帧视频", "4  超分", "5  提示词", "6  队列",
				"运镜方式", "高清重绘", "加入队列", "递归扫描", "跨盘绝不复制",
			},
		},
		{
			lang:  langEN,
			title: "Tela-EasyUI Help",
			keywords: []string{
				"Overview", "10-second video takes less than 10 minutes", "20, 30, 40, 50 series", "CUDA 13.x",
				"1  Generate Images", "2  Reference-to-Video", "3  First / Last Frame Video",
				"4  Upscaling", "5  Prompts", "6  Queue", "camera movement", "Add to queue", "Recursive model scan", "never copied",
			},
		},
	} {
		text, offsets := helpContent(tc.lang)
		if !strings.HasPrefix(text, tc.title) {
			t.Fatalf("%s: expected title %q, got %q", tc.lang, tc.title, text[:40])
		}
		if len(offsets) != 9 {
			t.Fatalf("%s: expected 9 sections, got %d", tc.lang, len(offsets))
		}
		units := len(utf16.Encode([]rune(text)))
		for i, off := range offsets {
			if off < 0 || off >= units {
				t.Fatalf("%s: offset %d (%d) out of range %d", tc.lang, i, off, units)
			}
			if i > 0 && off <= offsets[i-1] {
				t.Fatalf("%s: offsets not increasing at %d", tc.lang, i)
			}
		}
		for _, kw := range tc.keywords {
			if !strings.Contains(text, kw) {
				t.Errorf("%s: missing %q", tc.lang, kw)
			}
		}
	}
}
