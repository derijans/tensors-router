package transportbody

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	selectorValueLimit = 1024
	maxJSONNesting     = 1024
	streamBufferBytes  = 32 * 1024
	minBufferBytes     = 16
)

const (
	PathModel              = "model"
	PathImageModel         = "sd_model_checkpoint"
	PathOverrideImageModel = "override_settings.sd_model_checkpoint"
	objectFirstKeyState    = iota
	objectKeyState
	objectColonState
	objectValueState
	objectCommaState
	arrayFirstValueState
	arrayValueState
	arrayCommaState
)

type StringReplacement struct {
	From string
	To   string
}

type JSONRewrite struct {
	Replacements       map[string]StringReplacement
	Insertions         map[string]string
	DropRootFields     map[string]bool
	EscapeHTML         bool
	ChatTemplateKwargs *ChatTemplateKwargsRewrite
	GenerationDefaults *GenerationDefaultsRewrite
}

type ChatTemplateKwargsRewrite struct {
	Configured json.RawMessage
	ConfigWins bool
}

type JSONFields struct {
	Model              string
	ModelSet           bool
	ImageModel         string
	ImageModelSet      bool
	OverrideImageModel string
	OverrideModelSet   bool
	Width              int64
	WidthSet           bool
	Height             int64
	HeightSet          bool
	Count              int64
	CountSet           bool
	BatchSize          int64
	BatchSizeSet       bool
	BatchCount         int64
	BatchCountSet      bool
}

func InspectJSON(body Body) (JSONFields, error) {
	if body == nil || !body.Replayable() {
		return JSONFields{}, ErrSelectorRequired
	}
	attempt, err := body.OpenAttempt()
	if err != nil {
		return JSONFields{}, err
	}
	defer attempt.Close()
	return processJSON(attempt, io.Discard, JSONRewrite{})
}

func TransformJSON(body Body, rewrite JSONRewrite) Body {
	return Transform(body, 0, false, func(source io.ReadCloser) (io.ReadCloser, error) {
		return NewJSONTransformReadCloser(source, rewrite), nil
	})
}

func RewriteJSON(body []byte, rewrite JSONRewrite) ([]byte, error) {
	var output bytes.Buffer
	output.Grow(len(body))
	bufferBytes := max(minBufferBytes, min(len(body), streamBufferBytes))
	if _, err := runJSONProcessor(bufio.NewReaderSize(bytes.NewReader(body), bufferBytes), bufio.NewWriterSize(&output, bufferBytes), rewrite); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func NewJSONTransformReadCloser(source io.ReadCloser, rewrite JSONRewrite) io.ReadCloser {
	return newLazyTransformReadCloser(source, func(reader io.Reader, writer io.Writer) error {
		_, err := processJSON(reader, writer, rewrite)
		return err
	})
}

type jsonContainer struct {
	kind                     byte
	state                    int
	key                      string
	root                     bool
	override                 bool
	fieldCount               int
	chatTemplateKwargsSeen   bool
	generationDefaultsTarget bool
	seenGenerationDefaults   map[string]bool
	droppingField            bool
}

type jsonProcessor struct {
	reader   *bufio.Reader
	writer   *bufio.Writer
	rewrite  JSONRewrite
	fields   JSONFields
	stack    []jsonContainer
	started  bool
	complete bool

	generationDefaults    *generationDefaults
	generationOptionsSeen bool

	keptWriter    *bufio.Writer
	discardWriter *bufio.Writer
}

func processJSON(source io.Reader, destination io.Writer, rewrite JSONRewrite) (JSONFields, error) {
	return runJSONProcessor(bufio.NewReaderSize(source, streamBufferBytes), bufio.NewWriterSize(destination, streamBufferBytes), rewrite)
}

func runJSONProcessor(reader *bufio.Reader, writer *bufio.Writer, rewrite JSONRewrite) (JSONFields, error) {
	if rewrite.ChatTemplateKwargs != nil {
		if _, err := mergeChatTemplateKwargs(rewrite.ChatTemplateKwargs.Configured, nil, rewrite.ChatTemplateKwargs.ConfigWins); err != nil {
			return JSONFields{}, err
		}
		configured := append(json.RawMessage(nil), rewrite.ChatTemplateKwargs.Configured...)
		rewrite.ChatTemplateKwargs = &ChatTemplateKwargsRewrite{
			Configured: configured,
			ConfigWins: rewrite.ChatTemplateKwargs.ConfigWins,
		}
	}
	defaults, err := newGenerationDefaults(rewrite.GenerationDefaults)
	if err != nil {
		return JSONFields{}, err
	}
	processor := &jsonProcessor{
		reader:             reader,
		writer:             writer,
		rewrite:            rewrite,
		generationDefaults: defaults,
	}
	if rewrite.Replacements == nil {
		processor.rewrite.Replacements = map[string]StringReplacement{}
	}
	err = processor.run()
	flushErr := processor.outputWriter().Flush()
	if err != nil {
		return processor.fields, err
	}
	return processor.fields, flushErr
}

func (processor *jsonProcessor) run() error {
	for {
		value, err := processor.reader.ReadByte()
		if err == io.EOF {
			if !processor.complete || len(processor.stack) != 0 {
				return ErrInvalidJSON
			}
			return nil
		}
		if err != nil {
			return err
		}
		if isJSONWhitespace(value) {
			if err := processor.writer.WriteByte(value); err != nil {
				return err
			}
			if err := processor.flushLeadingWhitespaceBeforeWaiting(); err != nil {
				return err
			}
			continue
		}
		if len(processor.stack) == 0 {
			if processor.complete || processor.started || value != '{' {
				return ErrInvalidJSON
			}
			processor.started = true
			if err := processor.writer.WriteByte(value); err != nil {
				return err
			}
			root := jsonContainer{kind: '{', state: objectFirstKeyState, root: true}
			if processor.generationDefaults.targetsRoot() {
				root = newGenerationDefaultsTarget(root)
			}
			processor.stack = append(processor.stack, root)
			continue
		}
		if err := processor.consume(value); err != nil {
			return err
		}
	}
}

func (processor *jsonProcessor) flushLeadingWhitespaceBeforeWaiting() error {
	if processor.started || processor.reader.Buffered() > 0 {
		return nil
	}
	return processor.writer.Flush()
}

func (processor *jsonProcessor) writeRootStringField(container *jsonContainer, key string, value string) error {
	encodedValue, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return processor.writeRawField(container, key, encodedValue)
}

func (processor *jsonProcessor) shouldMergeChatTemplateKwargs(parent jsonContainer, path string) bool {
	return processor.rewrite.ChatTemplateKwargs != nil && parent.root && path == "chat_template_kwargs"
}

func (processor *jsonProcessor) valuePath(container jsonContainer) string {
	if container.kind != '{' {
		return ""
	}
	if container.root {
		return container.key
	}
	if container.override {
		return "override_settings." + container.key
	}
	return ""
}

func (processor *jsonProcessor) writeStringByte(value byte, escapeHTML bool) error {
	if escapeHTML {
		if escaped := htmlStringEscape(value); escaped != "" {
			_, err := processor.writer.WriteString(escaped)
			return err
		}
	}
	return processor.writer.WriteByte(value)
}

func htmlStringEscape(value byte) string {
	switch value {
	case '<':
		return `\u003c`
	case '>':
		return `\u003e`
	case '&':
		return `\u0026`
	default:
		return ""
	}
}

func validJSONEscape(value byte) bool {
	switch value {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't', 'u':
		return true
	default:
		return false
	}
}

func jsonHexDigit(value byte) bool {
	return value >= '0' && value <= '9' || value >= 'a' && value <= 'f' || value >= 'A' && value <= 'F'
}

func (processor *jsonProcessor) readTargetString() ([]byte, error) {
	raw := make([]byte, 0, 64)
	for {
		value, err := processor.reader.ReadByte()
		if err != nil {
			return nil, ErrInvalidJSON
		}
		if value < 0x20 {
			return nil, ErrInvalidJSON
		}
		if value == '"' {
			return raw, nil
		}
		if len(raw) >= selectorValueLimit {
			return nil, ErrSelectorTooLarge
		}
		raw = append(raw, value)
		if value == '\\' {
			escaped, err := processor.reader.ReadByte()
			if err != nil {
				return nil, ErrInvalidJSON
			}
			if len(raw) >= selectorValueLimit {
				return nil, ErrSelectorTooLarge
			}
			raw = append(raw, escaped)
		}
	}
}

func (processor *jsonProcessor) copyPrimitive(first byte) ([]byte, error) {
	token := []byte{first}
	if err := processor.writer.WriteByte(first); err != nil {
		return nil, err
	}
	for {
		value, err := processor.reader.ReadByte()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if isJSONDelimiter(value) {
			if err := processor.reader.UnreadByte(); err != nil {
				return nil, err
			}
			break
		}
		if len(token) > 128 {
			return nil, ErrInvalidJSON
		}
		token = append(token, value)
		if err := processor.writer.WriteByte(value); err != nil {
			return nil, err
		}
	}
	if !json.Valid(token) {
		return nil, ErrInvalidJSON
	}
	return token, nil
}

func (processor *jsonProcessor) assignSelector(path string, value string) {
	switch path {
	case PathModel:
		processor.fields.Model = strings.TrimSpace(value)
		processor.fields.ModelSet = true
	case PathImageModel:
		processor.fields.ImageModel = strings.TrimSpace(value)
		processor.fields.ImageModelSet = true
	case PathOverrideImageModel:
		processor.fields.OverrideImageModel = strings.TrimSpace(value)
		processor.fields.OverrideModelSet = true
	}
}

func (processor *jsonProcessor) assignPrimitive(path string, token []byte) {
	value, err := strconv.ParseFloat(string(token), 64)
	if err != nil {
		return
	}
	switch path {
	case "width", "image_width", "W":
		processor.fields.Width = int64(value)
		processor.fields.WidthSet = true
	case "height", "image_height", "H":
		processor.fields.Height = int64(value)
		processor.fields.HeightSet = true
	case "n":
		processor.fields.Count = int64(value)
		processor.fields.CountSet = true
	case "batch_size":
		processor.fields.BatchSize = int64(value)
		processor.fields.BatchSizeSet = true
	case "n_iter", "batch_count":
		processor.fields.BatchCount = int64(value)
		processor.fields.BatchCountSet = true
	}
}

func selectorPath(path string) bool {
	return path == PathModel || path == PathImageModel || path == PathOverrideImageModel
}

func (processor *jsonProcessor) replacesStringAt(path string) bool {
	if selectorPath(path) {
		return true
	}
	_, replaced := processor.rewrite.Replacements[path]
	return replaced && path != ""
}

func decodeJSONString(raw []byte) (string, error) {
	quoted := make([]byte, 0, len(raw)+2)
	quoted = append(append(append(quoted, '"'), raw...), '"')
	var value string
	if err := json.Unmarshal(quoted, &value); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	return value, nil
}

func isJSONWhitespace(value byte) bool {
	return value == ' ' || value == '\n' || value == '\r' || value == '\t'
}

func isJSONDelimiter(value byte) bool {
	return isJSONWhitespace(value) || value == ',' || value == '}' || value == ']'
}
