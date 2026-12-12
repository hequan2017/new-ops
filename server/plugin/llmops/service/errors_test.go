package service

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// TestCodeErrContract 业务错误构造：消息与 fmt.Errorf("[%d]…") 逐字一致，Code 进入错误字段，%w 形态保留 Unwrap 链
func TestCodeErrContract(t *testing.T) {
	cases := []struct {
		name string
		got  error
		want error
	}{
		{"静态文案", codeErr(ErrCodeKbNotFound, "知识库不存在"),
			fmt.Errorf("[%d]知识库不存在", ErrCodeKbNotFound)},
		{"文案含百分号", codeErr(ErrCodeKbNotFound, "进度 50%"),
			fmt.Errorf("[%d]%s", ErrCodeKbNotFound, "进度 50%")},
		{"格式化参数", codeErrf(ErrCodeKbNotFound, "用途非法: %s（%d）", "x%", 3),
			fmt.Errorf("[%d]用途非法: %s（%d）", ErrCodeKbNotFound, "x%", 3)},
		{"带原因", codeWrapf(ErrCodeKbNotFound, "节点 %s 失败", io.ErrUnexpectedEOF, "n1"),
			fmt.Errorf("[%d]节点 %s 失败: %w", ErrCodeKbNotFound, "n1", io.ErrUnexpectedEOF)},
	}
	for _, c := range cases {
		if c.got.Error() != c.want.Error() {
			t.Fatalf("%s: 消息应与 fmt.Errorf 形态一致，实际 %q，期望 %q", c.name, c.got.Error(), c.want.Error())
		}
		if errx.CodeOf(c.got) != ErrCodeKbNotFound {
			t.Fatalf("%s: 分段码应在错误字段，实际 code=%d", c.name, errx.CodeOf(c.got))
		}
	}
	if !errors.Is(codeWrapf(ErrCodeKbNotFound, "解析失败", io.ErrUnexpectedEOF), io.ErrUnexpectedEOF) {
		t.Fatal("codeWrapf 应保留 Unwrap 链")
	}
	if errx.CodeOf(fmt.Errorf("[%d]裸字符串嵌码", ErrCodeKbNotFound)) != 0 {
		t.Fatal("对照：字符串嵌码的普通错误不携带分段码")
	}
}
