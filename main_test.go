package main

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestCompareIndexes(t *testing.T) {
	tests := []struct {
		name        string
		source      bson.D
		target      bson.D
		wantReasons []string
	}{
		{
			name: "identical indexes",
			source: bson.D{
				{Key: "v", Value: int32(2)},
				{Key: "key", Value: bson.D{{Key: "_id", Value: int32(1)}}},
				{Key: "name", Value: "_id_"},
			},
			target: bson.D{
				{Key: "v", Value: int32(2)},
				{Key: "key", Value: bson.D{{Key: "_id", Value: int32(1)}}},
				{Key: "name", Value: "_id_"},
			},
		},
		{
			name: "key mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "a", Value: int32(1)}}},
				{Key: "name", Value: "a_1"},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "b", Value: int32(1)}}},
				{Key: "name", Value: "b_1"},
			},
			wantReasons: []string{"Key mismatch"},
		},
		{
			name: "unique existence mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "email", Value: int32(1)}}},
				{Key: "unique", Value: true},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "email", Value: int32(1)}}},
			},
			wantReasons: []string{"'unique' property existence mismatch"},
		},
		{
			name: "unique value mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "email", Value: int32(1)}}},
				{Key: "unique", Value: true},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "email", Value: int32(1)}}},
				{Key: "unique", Value: false},
			},
			wantReasons: []string{"'unique' property value mismatch"},
		},
		{
			name: "sparse existence mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "a", Value: int32(1)}}},
				{Key: "sparse", Value: true},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "a", Value: int32(1)}}},
			},
			wantReasons: []string{"'sparse' property existence mismatch"},
		},
		{
			name: "expireAfterSeconds mismatch across numeric types",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
				{Key: "expireAfterSeconds", Value: int32(3600)},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
				{Key: "expireAfterSeconds", Value: int64(7200)},
			},
			wantReasons: []string{"'expireAfterSeconds' property value mismatch"},
		},
		{
			name: "expireAfterSeconds equal across numeric types",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
				{Key: "expireAfterSeconds", Value: int32(3600)},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
				{Key: "expireAfterSeconds", Value: int64(3600)},
			},
		},
		{
			name: "expireAfterSeconds existence mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
				{Key: "expireAfterSeconds", Value: int32(60)},
			},
			wantReasons: []string{"'expireAfterSeconds' property existence mismatch"},
		},
		{
			name: "partialFilterExpression mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "status", Value: int32(1)}}},
				{Key: "partialFilterExpression", Value: bson.D{{Key: "status", Value: "active"}}},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "status", Value: int32(1)}}},
				{Key: "partialFilterExpression", Value: bson.D{{Key: "status", Value: "inactive"}}},
			},
			wantReasons: []string{"'partialFilterExpression' property value mismatch"},
		},
		{
			name: "collation mismatch",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "name", Value: int32(1)}}},
				{Key: "collation", Value: bson.D{{Key: "locale", Value: "en"}}},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "name", Value: int32(1)}}},
				{Key: "collation", Value: bson.D{{Key: "locale", Value: "ko"}}},
			},
			wantReasons: []string{"'collation' property value mismatch"},
		},
		{
			name: "multiple mismatches",
			source: bson.D{
				{Key: "key", Value: bson.D{{Key: "a", Value: int32(1)}}},
				{Key: "unique", Value: true},
				{Key: "expireAfterSeconds", Value: int32(10)},
			},
			target: bson.D{
				{Key: "key", Value: bson.D{{Key: "b", Value: int32(1)}}},
				{Key: "unique", Value: true},
				{Key: "expireAfterSeconds", Value: int32(20)},
			},
			wantReasons: []string{
				"Key mismatch",
				"'expireAfterSeconds' property value mismatch",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reasons := compareIndexes(tc.source, tc.target)
			if len(tc.wantReasons) == 0 {
				if len(reasons) != 0 {
					t.Fatalf("expected no mismatch reasons, got %v", reasons)
				}
				return
			}
			if len(reasons) != len(tc.wantReasons) {
				t.Fatalf("expected %d reasons %v, got %d: %v", len(tc.wantReasons), tc.wantReasons, len(reasons), reasons)
			}
			for i, want := range tc.wantReasons {
				if !strings.Contains(reasons[i], want) {
					t.Errorf("reason[%d] = %q, want substring %q", i, reasons[i], want)
				}
			}
		})
	}
}

func TestCompareBsonMElement(t *testing.T) {
	tests := []struct {
		name        string
		source      bson.M
		target      bson.M
		key         string
		wantReasons int
	}{
		{
			name:   "both absent",
			source: bson.M{"a": 1},
			target: bson.M{"a": 1},
			key:    "unique",
		},
		{
			name:   "both equal",
			source: bson.M{"unique": true},
			target: bson.M{"unique": true},
			key:    "unique",
		},
		{
			name:        "source only",
			source:      bson.M{"unique": true},
			target:      bson.M{},
			key:         "unique",
			wantReasons: 1,
		},
		{
			name:        "target only",
			source:      bson.M{},
			target:      bson.M{"unique": true},
			key:         "unique",
			wantReasons: 1,
		},
		{
			name:        "values differ",
			source:      bson.M{"sparse": true},
			target:      bson.M{"sparse": false},
			key:         "sparse",
			wantReasons: 1,
		},
		{
			name:        "nested docs differ",
			source:      bson.M{"collation": bson.M{"locale": "en"}},
			target:      bson.M{"collation": bson.M{"locale": "ko"}},
			key:         "collation",
			wantReasons: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var reasons []string
			compareBsonMElement(tc.source, tc.target, tc.key, &reasons)
			if len(reasons) != tc.wantReasons {
				t.Fatalf("expected %d reasons, got %d: %v", tc.wantReasons, len(reasons), reasons)
			}
		})
	}
}

func TestCompareExpireAfterSeconds(t *testing.T) {
	tests := []struct {
		name        string
		source      bson.M
		target      bson.M
		wantReasons int
	}{
		{
			name:   "both absent",
			source: bson.M{},
			target: bson.M{},
		},
		{
			name:   "same int32",
			source: bson.M{"expireAfterSeconds": int32(60)},
			target: bson.M{"expireAfterSeconds": int32(60)},
		},
		{
			name:   "same across int32 int64 float64",
			source: bson.M{"expireAfterSeconds": int32(60)},
			target: bson.M{"expireAfterSeconds": float64(60)},
		},
		{
			name:        "different values",
			source:      bson.M{"expireAfterSeconds": int32(60)},
			target:      bson.M{"expireAfterSeconds": int32(120)},
			wantReasons: 1,
		},
		{
			name:        "source only",
			source:      bson.M{"expireAfterSeconds": int32(60)},
			target:      bson.M{},
			wantReasons: 1,
		},
		{
			name:        "target only",
			source:      bson.M{},
			target:      bson.M{"expireAfterSeconds": int32(60)},
			wantReasons: 1,
		},
		{
			name:        "unsupported type",
			source:      bson.M{"expireAfterSeconds": "60"},
			target:      bson.M{"expireAfterSeconds": int32(60)},
			wantReasons: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var reasons []string
			compareExpireAfterSeconds(tc.source, tc.target, &reasons)
			if len(reasons) != tc.wantReasons {
				t.Fatalf("expected %d reasons, got %d: %v", tc.wantReasons, len(reasons), reasons)
			}
		})
	}
}

func TestToInt32E(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		want    int32
		wantErr bool
	}{
		{name: "int32", input: int32(7), want: 7},
		{name: "int64", input: int64(8), want: 8},
		{name: "float64", input: float64(9), want: 9},
		{name: "float64 truncates", input: float64(9.9), want: 9},
		{name: "string unsupported", input: "10", wantErr: true},
		{name: "nil unsupported", input: nil, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := toInt32E(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got value %d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestToInt64E(t *testing.T) {
	tests := []struct {
		name    string
		input   interface{}
		want    int64
		wantErr bool
	}{
		{name: "int32", input: int32(7), want: 7},
		{name: "int64", input: int64(8), want: 8},
		{name: "float64", input: float64(9), want: 9},
		{name: "float64 truncates", input: float64(9.9), want: 9},
		{name: "bool unsupported", input: true, wantErr: true},
		{name: "nil unsupported", input: nil, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := toInt64E(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got value %d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestGenerateCreateIndexStatement(t *testing.T) {
	tests := []struct {
		name      string
		collName  string
		indexData bson.D
		want      string
	}{
		{
			name:     "keys only",
			collName: "users",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "_id", Value: int32(1)}}},
			},
			want: "db.users.createIndex({ _id: 1 })",
		},
		{
			name:     "keys with name and unique",
			collName: "users",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "email", Value: int32(1)}}},
				{Key: "name", Value: "email_1"},
				{Key: "unique", Value: true},
			},
			want: `db.users.createIndex({ email: 1 }, { name: "email_1", unique: true })`,
		},
		{
			name:     "compound keys and sparse false omitted",
			collName: "orders",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "userId", Value: int32(1)}, {Key: "createdAt", Value: int32(-1)}}},
				{Key: "name", Value: "userId_1_createdAt_-1"},
				{Key: "sparse", Value: false},
			},
			want: `db.orders.createIndex({ userId: 1, createdAt: -1 }, { name: "userId_1_createdAt_-1" })`,
		},
		{
			name:     "sparse true",
			collName: "logs",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "field", Value: int32(1)}}},
				{Key: "sparse", Value: true},
			},
			want: "db.logs.createIndex({ field: 1 }, { sparse: true })",
		},
		{
			name:     "expireAfterSeconds",
			collName: "sessions",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "createdAt", Value: int32(1)}}},
				{Key: "name", Value: "createdAt_1"},
				{Key: "expireAfterSeconds", Value: int64(3600)},
			},
			want: `db.sessions.createIndex({ createdAt: 1 }, { name: "createdAt_1", expireAfterSeconds: 3600 })`,
		},
		{
			name:     "partialFilterExpression",
			collName: "users",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "email", Value: int32(1)}}},
				{Key: "partialFilterExpression", Value: bson.D{{Key: "active", Value: true}}},
			},
			want: `db.users.createIndex({ email: 1 }, { partialFilterExpression: {"active":true} })`,
		},
		{
			name:     "collation",
			collName: "users",
			indexData: bson.D{
				{Key: "key", Value: bson.D{{Key: "name", Value: int32(1)}}},
				{Key: "collation", Value: bson.D{{Key: "locale", Value: "en"}}},
			},
			want: `db.users.createIndex({ name: 1 }, { collation: {"locale":"en"} })`,
		},
		{
			name:     "missing key returns error comment",
			collName: "users",
			indexData: bson.D{
				{Key: "name", Value: "email_1"},
			},
			want: "// Error: Could not determine index keys",
		},
		{
			name:     "non-bson.D key returns error comment",
			collName: "users",
			indexData: bson.D{
				{Key: "key", Value: "not-a-document"},
			},
			want: "// Error: Could not determine index keys",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := generateCreateIndexStatement(tc.collName, tc.indexData)
			if got != tc.want {
				t.Fatalf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}
