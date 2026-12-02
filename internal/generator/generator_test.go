// Copyright 2021-2022 Zenauth Ltd.
// SPDX-License-Identifier: Apache-2.0

package generator_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"testing"
	"time"

	"github.com/cespare/xxhash/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/cerbos/protoc-gen-go-hashpb/internal/pb"
)

type Hashable interface {
	HashPB(hash.Hash, map[string]struct{})
}

func TestHashPB(t *testing.T) {
	testCases := []struct {
		name  string
		input Hashable
	}{
		{
			name:  "nil",
			input: (*pb.TestAllTypes)(nil),
		},
		{
			name:  "empty",
			input: &pb.TestAllTypes{},
		},
		{
			name:  "fully populated",
			input: mkTestAllTypesMsg(),
		},
		{
			name:  "fully populated nested",
			input: mkNestedTestAllTypesMsg(3),
		},
		{
			name:  "fully populated optional",
			input: mkTestAllTypesOptionalMsg(),
		},
		{
			name:  "fully populated optional and empty",
			input: mkTestAllTypesOptionalMsgEmpty(),
		},
	}

	options := []struct {
		name   string
		hashFn func() hash.Hash
	}{
		{name: "xxhash", hashFn: func() hash.Hash { return xxhash.New() }},
		{name: "sha256", hashFn: sha256.New},
	}

	for _, o := range options {
		t.Run(o.name, func(t *testing.T) {
			for _, tc := range testCases {
				t.Run(tc.name, func(t *testing.T) {
					h := o.hashFn()
					tc.input.HashPB(h, nil)
					have := h.Sum(nil)

					if len(have) == 0 {
						t.Fatal("Empty hash")
					}
				})
			}
		})
	}
}

func TestHashMapPB(t *testing.T) {
	m1 := mkTestMapTypesMsg(1)
	hm1 := sum64(m1, nil)
	m2 := mkTestMapTypesMsg(2)
	hm2 := sum64(m2, nil)

	if hm1 == hm2 {
		t.Fatalf("Expected h1 != h2")
	}
}

func TestIgnore(t *testing.T) {
	testCases := []struct {
		name   string
		input  func() Hashable
		ignore map[string]struct{}
	}{
		{
			name: "oneOfField",
			input: func() Hashable {
				m := mkTestAllTypesMsg()
				m.NestedType = &pb.TestAllTypes_SingleNestedEnum{
					SingleNestedEnum: pb.TestAllTypes_BAZ,
				}
				return m
			},
			ignore: map[string]struct{}{
				"cerbos.hashpb.test.TestAllTypes.nested_type": {},
			},
		},
		{
			name: "individualFields",
			input: func() Hashable {
				m := mkTestAllTypesMsg()
				m.SingleTimestamp = timestamppb.Now()
				m.MapBoolString = map[bool]string{false: "foo"}
				return m
			},
			ignore: map[string]struct{}{
				"cerbos.hashpb.test.TestAllTypes.single_timestamp": {},
				"cerbos.hashpb.test.TestAllTypes.map_bool_string":  {},
			},
		},
	}

	m1 := mkTestAllTypesMsg()
	m2 := mkTestAllTypesMsg()

	h1 := sum64(m1, nil)
	h2 := sum64(m2, nil)

	if h1 != h2 {
		t.Fatalf("Expected h1 == h2. Was h1=%d h2=%d", h1, h2)
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.input()
			h3 := sum64(input, nil)

			if h1 == h3 {
				t.Fatalf("Expected h1 != h3. Was h1=%d h3=%d", h1, h2)
			}

			h4 := sum64(m1, tc.ignore)
			h5 := sum64(input, tc.ignore)
			if h4 != h5 {
				t.Fatalf("Expected h4 == h5. Was h4=%d h5=%d", h4, h5)
			}
		})
	}
}

func TestWKTDefaultValues(t *testing.T) {
	values := []struct {
		name  string
		value *structpb.Value
	}{
		{
			name:  "bool",
			value: structpb.NewBoolValue(false),
		},
		{
			name:  "number",
			value: structpb.NewNumberValue(0),
		},
		{
			name:  "string",
			value: structpb.NewStringValue(""),
		},
		{
			name:  "null",
			value: structpb.NewNullValue(),
		},
		{
			name:  "list",
			value: structpb.NewListValue(&structpb.ListValue{}),
		},
		{
			name:  "struct",
			value: structpb.NewStructValue(&structpb.Struct{}),
		},
	}

	results := make(map[string]string, len(values))
	for _, v := range values {
		proto := &pb.TestAllTypes{SingleValue: v.value}
		hasher := sha256.New()
		proto.HashPB(hasher, nil)
		results[v.name] = hex.EncodeToString(hasher.Sum(nil))
	}

	for _, v1 := range values {
		for _, v2 := range values {
			t.Run(v1.name+"/"+v2.name, func(t *testing.T) {
				if v1.name != v2.name && results[v1.name] == results[v2.name] {
					t.Fatalf("hash of %s shouldn't equal hash of %s [%s]", v1.name, v2.name, results[v1.name])
				}
			})
		}
	}
}

func sum64(m Hashable, ignore map[string]struct{}) uint64 {
	h := xxhash.New()
	m.HashPB(h, ignore)
	return h.Sum64()
}

func mkNestedTestAllTypesMsg(nesting int) *pb.NestedTestAllTypes {
	m := &pb.NestedTestAllTypes{
		Payload: mkTestAllTypesMsg(),
	}

	if nesting <= 1 {
		return m
	}

	m.Child = mkNestedTestAllTypesMsg(nesting - 1)
	return m
}

func mkTestAllTypesMsg() *pb.TestAllTypes {
	return &pb.TestAllTypes{
		SingleInt32:           42,
		SingleInt64:           42,
		SingleUint32:          42,
		SingleUint64:          42,
		SingleSint32:          42,
		SingleSint64:          42,
		SingleFixed32:         42,
		SingleFixed64:         42,
		SingleSfixed32:        42,
		SingleSfixed64:        42,
		SingleFloat:           42.42,
		SingleDouble:          42.42,
		SingleBool:            true,
		SingleString:          "wibble wobble",
		SingleBytes:           []byte("wibble wobble"),
		StandaloneEnum:        pb.TestAllTypes_BAZ,
		SingleDuration:        durationpb.New(10 * time.Minute),
		SingleTimestamp:       timestamppb.New(time.Unix(1642694886, 0)),
		SingleInt64Wrapper:    wrapperspb.Int64(42),
		SingleStringWrapper:   wrapperspb.String("wibble wobble"),
		NestedType:            &pb.TestAllTypes_SingleNestedMessage{SingleNestedMessage: &pb.TestAllTypes_NestedMessage{Bb: 42}},
		RepeatedInt32:         []int32{1, 2, 3},
		RepeatedInt64:         []int64{1, 2, 3},
		RepeatedUint32:        []uint32{1, 2, 3},
		RepeatedUint64:        []uint64{1, 2, 3},
		RepeatedSint32:        []int32{1, 2, 3},
		RepeatedSint64:        []int64{1, 2, 3},
		RepeatedFixed32:       []uint32{1, 2, 3},
		RepeatedFixed64:       []uint64{1, 2, 3},
		RepeatedSfixed32:      []int32{1, 2, 3},
		RepeatedSfixed64:      []int64{1, 2, 3},
		RepeatedFloat:         []float32{1.2, 2.3, 3.4},
		RepeatedDouble:        []float64{1.2, 2.3, 3.4},
		RepeatedBool:          []bool{true, false, true},
		RepeatedString:        []string{"wibble", "wobble", "flub"},
		RepeatedBytes:         [][]byte{[]byte("wibble"), []byte("wobble"), []byte("flub")},
		RepeatedNestedMessage: []*pb.TestAllTypes_NestedMessage{{Bb: 1}, {Bb: 2}, {Bb: 3}},
		RepeatedNestedEnum:    []pb.TestAllTypes_NestedEnum{pb.TestAllTypes_BAR, pb.TestAllTypes_BAZ},
		MapStringString:       map[string]string{"a": "b", "c": "d", "e": "f"},
		MapUint64String:       map[uint64]string{1: "a", 2: "b", 3: "c"},
		MapInt32String:        map[int32]string{1: "a", 2: "b", 3: "c"},
		MapBoolString:         map[bool]string{true: "a", false: "b"},
		MapInt64NestedType:    map[int64]*pb.TestAllTypes_NestedMessage{1: {Bb: 1}},
	}
}

func mkTestMapTypesMsg(variant int) *pb.TestAllTypes {
	switch variant {
	case 1:
		return &pb.TestAllTypes{
			MapStringString:    map[string]string{"a": "b"},
			MapUint64String:    map[uint64]string{1: "a"},
			MapInt32String:     map[int32]string{1: "a"},
			MapBoolString:      map[bool]string{true: "a"},
			MapInt64NestedType: map[int64]*pb.TestAllTypes_NestedMessage{1: {Bb: 1}},
		}
	case 2:
		return &pb.TestAllTypes{
			MapStringString:    map[string]string{"b": "b"},
			MapUint64String:    map[uint64]string{2: "a"},
			MapInt32String:     map[int32]string{2: "a"},
			MapBoolString:      map[bool]string{false: "a"},
			MapInt64NestedType: map[int64]*pb.TestAllTypes_NestedMessage{2: {Bb: 1}},
		}
	default:
		panic("invalid variant")
	}
}

func mkTestAllTypesOptionalMsg() *pb.TestAllTypesOptional {
	return &pb.TestAllTypesOptional{
		SingleInt32:         proto.Int32(42),
		SingleInt64:         proto.Int64(42),
		SingleUint32:        proto.Uint32(42),
		SingleUint64:        proto.Uint64(42),
		SingleSint32:        proto.Int32(42),
		SingleSint64:        proto.Int64(42),
		SingleFixed32:       proto.Uint32(42),
		SingleFixed64:       proto.Uint64(42),
		SingleSfixed32:      proto.Int32(42),
		SingleSfixed64:      proto.Int64(42),
		SingleFloat:         proto.Float32(42.42),
		SingleDouble:        proto.Float64(42.42),
		SingleBool:          proto.Bool(true),
		SingleString:        proto.String("wibble wobble"),
		SingleBytes:         []byte("wibble wobble"),
		StandaloneEnum:      pb.TestAllTypesOptional_BAR.Enum(),
		SingleDuration:      durationpb.New(10 * time.Minute),
		SingleTimestamp:     timestamppb.New(time.Unix(1642694886, 0)),
		SingleInt64Wrapper:  wrapperspb.Int64(42),
		SingleStringWrapper: wrapperspb.String("wibble wobble"),
		SingleNestedMessage: &pb.TestAllTypesOptional_NestedMessage{Bb: proto.Int32(42)},
	}
}

func mkTestAllTypesOptionalMsgEmpty() *pb.TestAllTypesOptional {
	return &pb.TestAllTypesOptional{}
}

func BenchmarkHashPB(b *testing.B) {
	for _, n := range []int{1, 5, 10, 50, 100} {
		b.Run(fmt.Sprintf("nesting=%d", n), func(b *testing.B) {
			buf := make([]byte, 8)
			m := mkNestedTestAllTypesMsg(n)
			size := proto.Size(m)
			digest := xxhash.New()
			b.SetBytes(int64(size))
			b.ReportAllocs()

			for b.Loop() {
				digest.Reset()
				m.HashPB(digest, nil)
				_ = digest.Sum(buf)
			}
		})
	}
}

func BenchmarkHashPBBatch(b *testing.B) {
	const batchSize = 500
	for _, n := range []int{1, 5, 10} {
		b.Run(fmt.Sprintf("nesting=%d", n), func(b *testing.B) {
			msgs := make([]*pb.NestedTestAllTypes, batchSize)
			var totalSize int64
			for i := range msgs {
				msgs[i] = mkNestedTestAllTypesMsg(n)
				totalSize += int64(proto.Size(msgs[i]))
			}
			buf := make([]byte, 8)
			digest := xxhash.New()
			b.SetBytes(totalSize)
			b.ReportAllocs()

			for b.Loop() {
				digest.Reset()
				for _, m := range msgs {
					m.HashPB(digest, nil)
				}
				_ = digest.Sum(buf)
			}
		})
	}
}
