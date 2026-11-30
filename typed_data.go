package arca

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TypedDataField is one member of an EIP-712 struct type.
type TypedDataField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// TypedDataDocument is a typed-data document as eth_signTypedData_v4 takes
// it. Domain and Message keep their JSON values: strings, json.Number,
// bools, objects and arrays.
type TypedDataDocument struct {
	Types       map[string][]TypedDataField `json:"types"`
	PrimaryType string                      `json:"primaryType"`
	Domain      map[string]any              `json:"domain"`
	Message     map[string]any              `json:"message"`
}

// ParseTypedData decodes a typed-data document, keeping numbers exact.
func ParseTypedData(raw []byte) (TypedDataDocument, error) {
	var doc TypedDataDocument
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	err := dec.Decode(&doc)
	return doc, err
}

var (
	typedArrayType = regexp.MustCompile(`^(.*)\[(\d*)\]$`)
	typedIntType   = regexp.MustCompile(`^(u?)int(\d*)$`)
	typedBytesType = regexp.MustCompile(`^bytes(\d+)$`)
	typedAddress   = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	typedInteger   = regexp.MustCompile(`^-?(0x[0-9a-fA-F]+|[0-9]+)$`)
)

// HashTypedData is the EIP-712 signing hash of any typed-data document, as
// eth_signTypedData_v4 computes it: keccak256(0x1901 ‖ domainSeparator ‖
// hashStruct(primaryType, message)). The domain is hashed with the fields
// Types["EIP712Domain"] lists, so a salt domain is supported. It returns
// 0x-prefixed hex, or an error for a value that does not fit its type.
func HashTypedData(doc TypedDataDocument) (string, error) {
	if doc.Types["EIP712Domain"] == nil || doc.Types[doc.PrimaryType] == nil {
		return "", fmt.Errorf("eip712: the document names no EIP712Domain or primary type")
	}
	domain, err := typedHashStruct(doc.Types, "EIP712Domain", doc.Domain)
	if err != nil {
		return "", err
	}
	message, err := typedHashStruct(doc.Types, doc.PrimaryType, doc.Message)
	if err != nil {
		return "", err
	}
	return "0x" + hex.EncodeToString(keccak256(append(append([]byte{0x19, 0x01}, domain...), message...))), nil
}

func typedDependencies(types map[string][]TypedDataField, typ string, found map[string]bool) {
	base := typ
	for typedArrayType.MatchString(base) {
		base = typedArrayType.FindStringSubmatch(base)[1]
	}
	if found[base] || types[base] == nil {
		return
	}
	found[base] = true
	for _, f := range types[base] {
		typedDependencies(types, f.Type, found)
	}
}

func typedEncodeType(types map[string][]TypedDataField, primary string) string {
	found := map[string]bool{}
	typedDependencies(types, primary, found)
	delete(found, primary)
	deps := make([]string, 0, len(found))
	for d := range found {
		deps = append(deps, d)
	}
	sort.Strings(deps)
	var b strings.Builder
	for _, t := range append([]string{primary}, deps...) {
		parts := make([]string, len(types[t]))
		for i, f := range types[t] {
			parts[i] = f.Type + " " + f.Name
		}
		b.WriteString(t + "(" + strings.Join(parts, ",") + ")")
	}
	return b.String()
}

func typedHashStruct(types map[string][]TypedDataField, typ string, value any) ([]byte, error) {
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("eip712: %s needs an object", typ)
	}
	enc := keccak256([]byte(typedEncodeType(types, typ)))
	for _, f := range types[typ] {
		v, present := obj[f.Name]
		if !present {
			return nil, fmt.Errorf("eip712: %s.%s is missing", typ, f.Name)
		}
		word, err := typedEncodeValue(types, f.Type, v)
		if err != nil {
			return nil, err
		}
		enc = append(enc, word...)
	}
	return keccak256(enc), nil
}

func typedInt(value any) (*big.Int, bool) {
	var s string
	switch v := value.(type) {
	case json.Number:
		s = v.String()
	case string:
		s = v
	case float64:
		if v != float64(int64(v)) {
			return nil, false
		}
		s = strconv.FormatInt(int64(v), 10)
	default:
		return nil, false
	}
	if !typedInteger.MatchString(s) {
		return nil, false
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	n := new(big.Int)
	if strings.HasPrefix(s, "0x") {
		n.SetString(s[2:], 16)
	} else {
		n.SetString(s, 10)
	}
	if neg {
		n.Neg(n)
	}
	return n, true
}

func typedEncodeValue(types map[string][]TypedDataField, typ string, value any) ([]byte, error) {
	if m := typedArrayType.FindStringSubmatch(typ); m != nil {
		items, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("eip712: %s needs an array", typ)
		}
		if m[2] != "" && strconv.Itoa(len(items)) != m[2] {
			return nil, fmt.Errorf("eip712: %s needs %s items", typ, m[2])
		}
		var enc []byte
		for _, item := range items {
			word, err := typedEncodeValue(types, m[1], item)
			if err != nil {
				return nil, err
			}
			enc = append(enc, word...)
		}
		return keccak256(enc), nil
	}
	if types[typ] != nil {
		return typedHashStruct(types, typ, value)
	}
	word := make([]byte, 32)
	switch typ {
	case "string":
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("eip712: string needs a string")
		}
		return keccak256([]byte(s)), nil
	case "bytes":
		s, _ := value.(string)
		b, err := hex.DecodeString(strings.TrimPrefix(s, "0x"))
		if err != nil {
			return nil, fmt.Errorf("eip712: bytes needs hex")
		}
		return keccak256(b), nil
	case "bool":
		b, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("eip712: bool needs true or false")
		}
		if b {
			word[31] = 1
		}
		return word, nil
	case "address":
		s, _ := value.(string)
		if !typedAddress.MatchString(s) {
			return nil, fmt.Errorf("eip712: %v is not an address", value)
		}
		b, _ := hex.DecodeString(s[2:])
		copy(word[12:], b)
		return word, nil
	}
	if m := typedIntType.FindStringSubmatch(typ); m != nil {
		bits := 256
		if m[2] != "" {
			bits, _ = strconv.Atoi(m[2])
		}
		n, ok := typedInt(value)
		if !ok {
			return nil, fmt.Errorf("eip712: %v is not an integer", value)
		}
		signed := m[1] == ""
		lo, hi := new(big.Int), new(big.Int).Lsh(big.NewInt(1), uint(bits))
		if signed {
			lo = new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), uint(bits-1)))
			hi = new(big.Int).Lsh(big.NewInt(1), uint(bits-1))
		}
		if n.Cmp(lo) < 0 || n.Cmp(hi) >= 0 {
			return nil, fmt.Errorf("eip712: %s is out of range for %s", n, typ)
		}
		if n.Sign() < 0 {
			n = new(big.Int).Add(n, new(big.Int).Lsh(big.NewInt(1), 256))
		}
		n.FillBytes(word)
		return word, nil
	}
	if m := typedBytesType.FindStringSubmatch(typ); m != nil {
		size, _ := strconv.Atoi(m[1])
		s, _ := value.(string)
		b, err := hex.DecodeString(strings.TrimPrefix(s, "0x"))
		if err != nil || !strings.HasPrefix(s, "0x") || len(b) != size || size < 1 || size > 32 {
			return nil, fmt.Errorf("eip712: %v is not %s", value, typ)
		}
		copy(word, b)
		return word, nil
	}
	return nil, fmt.Errorf("eip712: unknown type %s", typ)
}
