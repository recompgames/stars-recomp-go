package gamedata

import (
	"reflect"
	"testing"
)

func TestHalfBytes(t *testing.T) {
	characters := make([]byte, 40)
	for n := range characters {
		characters[n] = byte('0' + n)
	}
	for _, c := range []struct {
		packed       []byte
		first, count int
		want         string
	}{
		{[]byte{0xf1}, 0, 2, string(characters[16])},
		{[]byte{0x0f}, 0, 1, string(characters[0])},
		{[]byte{0xff, 0x0f}, 0, 3, string(characters[30])},
		{[]byte{0x5f, 0x12}, 1, 3, string([]byte{characters[16], characters[2]})},
		{nil, 0, 0, ""},
	} {
		if got := unpackHalfBytes(c.packed, c.first, c.count, characters); got != c.want {
			t.Errorf("%x: got %q, want %q", c.packed, got, c.want)
		}
	}
}

func TestTextCounts(t *testing.T) {
	d := load(t)
	got := []int{len(d.texts), len(d.messages), len(d.valueCounts), len(d.planetNames), len(d.tutorial)}
	if want := []int{1313, 385, 385, 999, 640}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, ok := d.Text(1313); ok {
		t.Error("text 1313 exists")
	}
	if _, ok := d.MessageFormat(-1); ok {
		t.Error("message -1 exists")
	}
}

func TestPlanetNameWraps(t *testing.T) {
	d := load(t)
	if d.PlanetName(999) != d.PlanetName(0) {
		t.Error("name 999 is not name 0")
	}
	for n := range 999 {
		name := d.PlanetName(n)
		for i := range len(name) {
			if (i == 0 || name[i-1] == ' ' || name[i-1] == '-') && name[i] >= 'a' && name[i] <= 'z' {
				t.Errorf("%d: %q", n, name)
			}
		}
		// nine names start with a digit
		if name == "" || (name[0] < 'A' || name[0] > 'Z') && (name[0] < '0' || name[0] > '9') {
			t.Errorf("%d: %q does not start with a capital letter or a digit", n, name)
		}
	}
}

func optional(text string, ok bool) any {
	if !ok {
		return nil
	}
	return text
}

func textsJSON(d *Data) (texts, messages, tutorial map[string]any) {
	strings, omitted := []any{}, []int{}
	for n := range d.texts {
		text, ok := d.Text(n)
		strings = append(strings, optional(text, ok))
		if !ok {
			omitted = append(omitted, n)
		}
	}
	texts = map[string]any{"strings": strings, "omitted": omitted}
	formats, omitted := []any{}, []int{}
	for n := range d.messages {
		text, ok := d.MessageFormat(n)
		formats = append(formats, map[string]any{"id": n, "values": d.MessageValueCount(n), "format": optional(text, ok)})
		if !ok {
			omitted = append(omitted, n)
		}
	}
	messages = map[string]any{"messages": formats, "omitted": omitted}
	paragraphs := []string{}
	for n := range d.tutorial {
		paragraphs = append(paragraphs, d.TutorialText(n))
	}
	tutorial = map[string]any{"paragraphs": paragraphs, "omitted": []int{}, "default_queues": d.Tutorial.DefaultQueues,
		"transport_orders": d.Tutorial.TransportOrders}
	return texts, messages, tutorial
}

func TestOmittedTexts(t *testing.T) {
	// the lists themselves are compared with the extractor's in TestTextsAgainstExtractor
	d := load(t)
	for _, n := range omittedTexts {
		if text, ok := d.Text(n); ok || text != "" || d.texts[n] != "" {
			t.Errorf("text %d is not left out", n)
		}
	}
	for _, n := range omittedMessages {
		if text, ok := d.MessageFormat(n); ok || text != "" || d.messages[n] != "" {
			t.Errorf("message %d is not left out", n)
		}
	}
}

func TestTextsAgainstExtractor(t *testing.T) {
	d := load(t)
	texts, messages, tutorial := textsJSON(d)
	compareWithExtractor(t, map[string]any{"texts": texts, "messages": messages, "tutorial": tutorial, "planet_names": d.planetNames})
}
