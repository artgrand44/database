package artdb

import (
	"bytes"
	"encoding/binary"
	"math"
)

func readByte(buffer *bytes.Buffer) byte {
	result, _ := buffer.ReadByte()

	return result
}

func readBool(buffer *bytes.Buffer) bool {
	val := readByte(buffer)
	return val == 1
}

func readBytes(count int, buffer *bytes.Buffer) []byte {
	bytes := make([]byte, count)

	buffer.Read(bytes)
	return bytes
}

func readFloat32(buffer *bytes.Buffer) float32 {
	data := readBytes(4, buffer)
	bits := binary.LittleEndian.Uint32(data)

	return math.Float32frombits(bits)
}

func readFloat64(buffer *bytes.Buffer) float64 {
	data := readBytes(8, buffer)
	bits := binary.LittleEndian.Uint64(data)

	return math.Float64frombits(bits)
}
func readInt(buffer *bytes.Buffer) int {
	data := readBytes(4, buffer)

	return int(binary.BigEndian.Uint32(data))
}

func readInt16(buffer *bytes.Buffer) int16 {
	data := readBytes(2, buffer)

	return int16(binary.BigEndian.Uint16(data))
}

func readInt64(buffer *bytes.Buffer) int64 {
	data := readBytes(8, buffer)

	return int64(binary.BigEndian.Uint64(data))
}

func readString(buffer *bytes.Buffer) string {
	count := readInt(buffer)

	return string(readBytes(count, buffer))
}

func readObject(data []byte) any {
	var buf bytes.Buffer

	buf.Reset()
	buf.Write(data)

	return readObjectFrom(&buf)
}

func readObjectFrom(buffer *bytes.Buffer) any {
	typ := ObjectType(readByte(buffer))

	switch typ {
	case ObjectTypeBoolean:
		return readByte(buffer) != 0
	case ObjectTypeByte:
		return readByte(buffer)
	case ObjectTypeFloat:
		return readFloat32(buffer)
	case ObjectTypeDouble:
		return readFloat64(buffer)
	case ObjectTypeInteger:
		return readInt(buffer)
	case ObjectTypeLong:
		return readInt64(buffer)
	case ObjectTypeShort:
		return readInt16(buffer)
	case ObjectTypeString:
		return readString(buffer)
	case ObjectTypeDocument:
		return (&Document{}).read(buffer)
	case ObjectTypeDocumentSet:
		return (&DocumentSet{}).read(buffer)
	case ObjectTypeGUID:
		return GUID{}.read(buffer)
	case ObjectTypeClientArgs:
		args := &ClientArgs{}

		args.load(buffer)
		return args
	case ObjectTypeDBNull:
		return DBNull{value: readObjectFrom(buffer)}
	default:
		return nil
	}

}
