package gamedata

// Texts about serial numbers and registration are left out; these are their
// numbers, so that all other numbers stay right.
var (
	omittedTexts    = [...]int{232, 1209, 1210, 1211, 1212}
	omittedMessages = [...]int{256, 257, 258, 259, 260, 261, 262, 263}
)

const planetNameCount = 999

func (d *Data) readTexts() {
	d.texts = packedTexts(d.Image.Segment(8), 56, 140, 182, 1495, 1313)
	for _, n := range omittedTexts {
		d.texts[n] = ""
	}
	d.planetNames = packedTexts(d.Image.Segment(8), 28950, 29002, 29034, 30033, planetNameCount)
	d.messages = packedTexts(d.Image.Segment(6), 4085, 4157, 4171, 4556, 385)
	for _, n := range omittedMessages {
		d.messages[n] = ""
	}
	d.valueCounts = values[int8](d.Image.Segment(6), 0x0e74, len(d.messages))
	d.tutorial = packedTexts(d.Image.Segment(31), 522, 598, 618, 1258, 640)
}

// packedTexts unpacks a table of texts: a list of characters, a word per 64
// texts (offset from textsAt) and a byte per text (its length in half bytes).
func packedTexts(segment []byte, charactersAt, blocksAt, lengthsAt, textsAt, count int) []string {
	characters := segment[charactersAt:blocksAt]
	texts := make([]string, count)
	var packed []byte
	first := 0
	for n := range texts {
		if n%64 == 0 {
			packed = segment[textsAt+int(get[uint16](segment, blocksAt+n/64*2)):]
			first = 0
		}
		length := int(segment[lengthsAt+n])
		texts[n] = unpackHalfBytes(packed, first, length, characters)
		first += length
	}
	return texts
}

// unpackHalfBytes reads count half bytes, the high half of a byte first. They
// are added up until one is not 15; the sum is a place in characters.
func unpackHalfBytes(packed []byte, first, count int, characters []byte) string {
	var out []byte
	sum := 0
	for n := first; n < first+count; n++ {
		half := int(packed[n/2] >> 4)
		if n%2 != 0 {
			half = int(packed[n/2] & 15)
		}
		sum += half
		if half != 15 {
			out = append(out, characters[sum])
			sum = 0
		}
	}
	return latin1(out)
}

// Text returns text n of the game. It answers false for a number that does not
// exist or whose text is left out.
func (d *Data) Text(n int) (string, bool) {
	return textOf(d.texts, omittedTexts[:], n)
}

// MessageFormat returns the format of message n, with false as in Text.
func (d *Data) MessageFormat(n int) (string, bool) {
	return textOf(d.messages, omittedMessages[:], n)
}

func textOf(texts []string, omitted []int, n int) (string, bool) {
	if n < 0 || n >= len(texts) {
		return "", false
	}
	for _, o := range omitted {
		if n == o {
			return "", false
		}
	}
	return texts[n], true
}

// MessageValueCount says how many values a record of message n (0 to 384) holds.
// It is also right for the messages whose format is left out.
func (d *Data) MessageValueCount(n int) int { return int(d.valueCounts[n]) }

// PlanetName returns the name with number n >= 0; from 999 on the names start
// again. They are stored in lower case; each word gets a capital.
func (d *Data) PlanetName(n int) string {
	name := []byte(d.planetNames[n%planetNameCount])
	wordStart := true
	for i, c := range name {
		if wordStart && c >= 'a' && c <= 'z' {
			name[i] = c - 'a' + 'A'
		}
		wordStart = c == ' ' || c == '-'
	}
	return string(name)
}

// TutorialText returns paragraph n (0 to 639) of the tutorial.
func (d *Data) TutorialText(n int) string { return d.tutorial[n] }
