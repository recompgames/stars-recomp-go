package ui

import (
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestWrongPasswordKeepsText(t *testing.T) {
	const incorrect = 230
	a, in := newProgram(t)
	a.askPassword(1, false, func(string) { t.Error("a wrong password is right") }, nil)
	d := top(t, a)
	text := field(d, idPasswordText)
	text.SetText("wrong")
	d.Default.OnClick()
	update(t, a)
	if top(t, a) != d || !d.Default.Disabled {
		t.Fatal("no wait before the message")
	}
	ofType[*clock](t, a)[0].next = time.Now()
	until(t, a, "the message", func() bool { return top(t, a) != d })
	says(t, a, a.Text(incorrect), "OK")
	update(t, a)
	if top(t, a) != d || d.Default.Disabled || a.Stack.Focused() != text || text.Text() != "wrong" {
		t.Fatal("no next try with the text that was typed")
	}
	in.typed(t, a, "x")
	if text.Text() != "x" {
		t.Error("the text was not selected as a whole")
	}
}

func TestNewPasswordsDiffer(t *testing.T) {
	const notTheSame = 231
	a, in := newProgram(t)
	a.newPassword(false, func(string) { t.Error("two different passwords are taken") })
	d := top(t, a)
	first, second := field(d, idPasswordText), field(d, idPasswordAgain)
	first.SetText("one")
	second.SetText("two")
	a.Stack.SetFocus(second)
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	says(t, a, a.Text(notTheSame), "OK")
	in.typed(t, a, "x")
	if a.Stack.Focused() != first || first.Text() != "x" || second.Text() != "two" {
		t.Error("the first text was not selected as a whole")
	}
}
