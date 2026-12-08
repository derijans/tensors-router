package transportbody

import (
	"bufio"
	"io"
)

const heldRootKeyLimit = 8 * selectorValueLimit

type heldRootKey struct {
	target   *bufio.Writer
	prefix   []byte
	held     []byte
	released bool
}

func (key *heldRootKey) Write(content []byte) (int, error) {
	if !key.released && len(key.held)+len(content) <= heldRootKeyLimit {
		key.held = append(key.held, content...)
		return len(content), nil
	}
	if err := key.release(); err != nil {
		return 0, err
	}
	return key.target.Write(content)
}

func (key *heldRootKey) release() error {
	if key.released {
		return nil
	}
	key.released = true
	if _, err := key.target.Write(key.prefix); err != nil {
		return err
	}
	_, err := key.target.Write(key.held)
	return err
}

func (processor *jsonProcessor) dropsRootFields() bool {
	return len(processor.rewrite.DropRootFields) > 0
}

func (processor *jsonProcessor) consumeRootKeyWithDrops(index int) error {
	container := &processor.stack[index]
	held := &heldRootKey{target: processor.writer}
	if container.fieldCount > 0 {
		held.prefix = []byte{','}
	}
	raw, overflow, err := processor.copyRootKeyInto(held)
	if err != nil {
		return err
	}
	key, err := decodedObjectKey(raw, overflow)
	if err != nil {
		return err
	}
	if !overflow && processor.rewrite.DropRootFields[key] {
		processor.startDroppingRootField(container, key)
		return nil
	}
	if err := held.release(); err != nil {
		return err
	}
	return processor.acceptObjectKey(container, key)
}

func (processor *jsonProcessor) copyRootKeyInto(held *heldRootKey) ([]byte, bool, error) {
	kept := processor.writer
	processor.writer = bufio.NewWriterSize(held, minBufferBytes)
	defer func() { processor.writer = kept }()
	if err := processor.writer.WriteByte('"'); err != nil {
		return nil, false, err
	}
	raw, overflow, err := processor.copyString(selectorValueLimit, processor.rewrite.EscapeHTML)
	if err != nil {
		return nil, overflow, err
	}
	return raw, overflow, processor.writer.Flush()
}

func (processor *jsonProcessor) startDroppingRootField(container *jsonContainer, key string) {
	container.key = key
	container.droppingField = true
	container.state = objectColonState
	if processor.discardWriter == nil {
		processor.discardWriter = bufio.NewWriterSize(io.Discard, minBufferBytes)
	}
	processor.keptWriter = processor.writer
	processor.writer = processor.discardWriter
}

func (processor *jsonProcessor) finishDroppedRootField() {
	if processor.keptWriter == nil || len(processor.stack) != 1 || processor.stack[0].state != objectCommaState {
		return
	}
	processor.writer = processor.keptWriter
	processor.keptWriter = nil
	processor.stack[0].droppingField = false
}

func (processor *jsonProcessor) outputWriter() *bufio.Writer {
	if processor.keptWriter != nil {
		return processor.keptWriter
	}
	return processor.writer
}
