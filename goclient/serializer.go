package artdb

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

func isSerializable(obj any) bool {
	if obj == nil {
		return false
	}

	switch obj.(type) {
	case bool:
		return true
	case byte:
		return true
	case float32:
		return true
	case float64:
		return true
	case int:
		return true
	case int16:
		return true
	case int32:
		return true
	case int64:
		return true
	case string:
		return true
	case Document:
		return true
	case *Document:
		return true
	case DocumentSet:
		return true
	case *DocumentSet:
		return true
	case GUID:
		return true
	case *GUID:
		return true
	case ClientArgs:
		return true
	case *ClientArgs:
		return true

	default:
		return false
	}

}

func writeByte(data byte, buffer *bytes.Buffer) {
	buffer.WriteByte(data)
}

func writeBool(data bool, buffer *bytes.Buffer) {
	if data {
		buffer.WriteByte(1)
	} else {
		buffer.WriteByte(0)
	}
}

func writeBytes(data []byte, buffer *bytes.Buffer) {
	buffer.Write(data)
}

func writeFloat32(data float32, buffer *bytes.Buffer) {
	buf := make([]byte, 4)

	binary.LittleEndian.PutUint32(buf, math.Float32bits(data))

	if err := binary.Write(buffer, binary.BigEndian, buf); err != nil {
		fmt.Println(err)
	}
}

func writeFloat64(data float64, buffer *bytes.Buffer) {
	buf := make([]byte, 8)

	binary.LittleEndian.PutUint64(buf, math.Float64bits(data))

	if err := binary.Write(buffer, binary.BigEndian, buf); err != nil {
		fmt.Println(err)
	}
}

func writeInt(data int, buffer *bytes.Buffer) {
	if err := binary.Write(buffer, binary.BigEndian, int32(data)); err != nil {
		fmt.Println(err)
	}
}

func writeInt16(data int16, buffer *bytes.Buffer) {
	binary.Write(buffer, binary.BigEndian, data)
}

func writeInt64(data int64, buffer *bytes.Buffer) {
	if err := binary.Write(buffer, binary.BigEndian, data); err != nil {
		fmt.Println(err)
	}
}

func writeString(data string, buffer *bytes.Buffer) {
	bytes := []byte(data)

	writeInt(len(bytes), buffer)
	buffer.Write(bytes)
}

func writeObject(obj any) []byte {
	var buf bytes.Buffer

	buf.Reset()

	writeObjectTo(obj, &buf)

	return buf.Bytes()

}

func writeObjectTo(obj any, buffer *bytes.Buffer) {
	if obj == nil {
		writeByte(byte(ObjectTypeDBNull), buffer)
		return
	}

	switch v := obj.(type) {
	case bool:
		writeByte(byte(ObjectTypeBoolean), buffer)
		writeBool(v, buffer)
	case byte:
		writeByte(byte(ObjectTypeByte), buffer)
		writeByte(v, buffer)
	case float32:
		writeByte(byte(ObjectTypeFloat), buffer)
		writeFloat32(v, buffer)
	case float64:
		writeByte(byte(ObjectTypeDouble), buffer)
		writeFloat64(v, buffer)
	case int:
		writeByte(byte(ObjectTypeInteger), buffer)
		writeInt(v, buffer)
	case int32:
		writeByte(byte(ObjectTypeInteger), buffer)
		writeInt(int(v), buffer)
	case int16:
		writeByte(byte(ObjectTypeShort), buffer)
		writeInt16(v, buffer)
	case int64:
		writeByte(byte(ObjectTypeLong), buffer)
		writeInt64(v, buffer)
	case string:
		writeByte(byte(ObjectTypeString), buffer)
		writeString(v, buffer)
	case Document:
		writeByte(byte(ObjectTypeDocument), buffer)
		v.write(buffer)
	case *Document:
		writeByte(byte(ObjectTypeDocument), buffer)
		v.write(buffer)
	case DocumentSet:
		writeByte(byte(ObjectTypeDocumentSet), buffer)
		v.write(buffer)
	case *DocumentSet:
		writeByte(byte(ObjectTypeDocumentSet), buffer)
		v.write(buffer)
	case GUID:
		writeByte(byte(ObjectTypeGUID), buffer)
		v.write(buffer)
	case *GUID:
		writeByte(byte(ObjectTypeGUID), buffer)
		v.write(buffer)
	case ClientArgs:
		writeByte(byte(ObjectTypeClientArgs), buffer)
		v.write(buffer)
	case *ClientArgs:
		writeByte(byte(ObjectTypeClientArgs), buffer)
		v.write(buffer)
	case DBNull:
		writeByte(byte(ObjectTypeDBNull), buffer)
		writeObjectTo(v.value, buffer)
	default:
		fmt.Printf("Unknown type: %T\n", v)
	}

}
