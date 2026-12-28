package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func startTestMongo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("mongod"); err != nil {
		t.Fatalf("mongod not found in PATH; MongoDB integration tests require mongod: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to find free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	dir := t.TempDir()
	logPath := filepath.Join(dir, "mongod.log")
	cmd := exec.Command("mongod",
		"--dbpath", dir,
		"--bind_ip", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--logpath", logPath,
		"--quiet",
	)
	if err := cmd.Start(); err != nil {
		t.Fatalf("failed to start mongod: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	uri := fmt.Sprintf("mongodb://127.0.0.1:%d", port)
	deadline := time.Now().Add(20 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		client, err := mongo.Connect(options.Client().ApplyURI(uri))
		if err == nil {
			err = client.Ping(ctx, nil)
			_ = client.Disconnect(ctx)
		}
		cancel()
		if err == nil {
			return uri
		}
		if time.Now().After(deadline) {
			logData, _ := os.ReadFile(logPath)
			t.Fatalf("mongod did not become ready: %v\n%s", err, logData)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runMainCapture(t *testing.T, args ...string) string {
	t.Helper()

	origArgs := os.Args
	origFlag := flag.CommandLine
	origStdout := os.Stdout
	origLogWriter := log.Writer()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}

	os.Args = append([]string{"mongodb-index-comparer"}, args...)
	flag.CommandLine = flag.NewFlagSet("mongodb-index-comparer", flag.ExitOnError)
	os.Stdout = w
	log.SetOutput(w)

	main()

	_ = w.Close()
	os.Args = origArgs
	flag.CommandLine = origFlag
	os.Stdout = origStdout
	log.SetOutput(origLogWriter)

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatalf("failed to read captured output: %v", err)
	}
	_ = r.Close()
	return buf.String()
}

func TestBinaryNotTrackedByGit(t *testing.T) {
	cmd := exec.Command("git", "ls-files", "--", "mongodb-index-comparer")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to run git ls-files: %v\n%s", err, out)
	}
	if tracked := strings.TrimSpace(string(out)); tracked != "" {
		t.Fatalf("built binary must not be tracked by git, found tracked path: %s", tracked)
	}
}

func TestMainComparisonAndOutputBranches(t *testing.T) {
	uri := startTestMongo(t)
	ctx := context.Background()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("failed to connect to mongod: %v", err)
	}
	defer client.Disconnect(ctx)

	sourceDB := client.Database("source_db")
	targetDB := client.Database("target_db")

	if _, err := sourceDB.Collection("items").InsertMany(ctx, []interface{}{
		bson.D{{Key: "tag", Value: "keep"}, {Key: "a", Value: 1}},
		bson.D{{Key: "tag", Value: "keep"}, {Key: "b", Value: 2}},
		bson.D{{Key: "tag", Value: "skip"}},
	}); err != nil {
		t.Fatalf("failed to insert source items: %v", err)
	}
	if _, err := targetDB.Collection("items").InsertMany(ctx, []interface{}{
		bson.D{{Key: "tag", Value: "keep"}, {Key: "a", Value: 1}},
		bson.D{{Key: "tag", Value: "skip"}, {Key: "c", Value: 3}},
	}); err != nil {
		t.Fatalf("failed to insert target items: %v", err)
	}
	if _, err := sourceDB.Collection("same").InsertOne(ctx, bson.D{{Key: "k", Value: 1}}); err != nil {
		t.Fatalf("failed to insert source same: %v", err)
	}
	if _, err := targetDB.Collection("same").InsertOne(ctx, bson.D{{Key: "k", Value: 1}}); err != nil {
		t.Fatalf("failed to insert target same: %v", err)
	}

	// Matching index on both sides.
	matchModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "match", Value: int32(1)}},
		Options: options.Index().SetName("match_1"),
	}
	if _, err := sourceDB.Collection("items").Indexes().CreateOne(ctx, matchModel); err != nil {
		t.Fatalf("failed to create source match index: %v", err)
	}
	if _, err := targetDB.Collection("items").Indexes().CreateOne(ctx, matchModel); err != nil {
		t.Fatalf("failed to create target match index: %v", err)
	}

	// Same index name but mismatched key definition.
	if _, err := sourceDB.Collection("items").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "srcField", Value: int32(1)}},
		Options: options.Index().SetName("mismatch_1"),
	}); err != nil {
		t.Fatalf("failed to create source mismatch index: %v", err)
	}
	if _, err := targetDB.Collection("items").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "tgtField", Value: int32(1)}},
		Options: options.Index().SetName("mismatch_1"),
	}); err != nil {
		t.Fatalf("failed to create target mismatch index: %v", err)
	}

	// Source-only indexes covering all supported options.
	if _, err := sourceDB.Collection("items").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "s", Value: int32(1)}},
		Options: options.Index().
			SetName("src_only_1").
			SetUnique(true).
			SetSparse(true).
			SetExpireAfterSeconds(3600),
	}); err != nil {
		t.Fatalf("failed to create source-only sparse index: %v", err)
	}
	if _, err := sourceDB.Collection("items").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "p", Value: int32(1)}},
		Options: options.Index().
			SetName("src_only_partial").
			SetPartialFilterExpression(bson.D{{Key: "active", Value: true}}).
			SetCollation(&options.Collation{Locale: "en"}),
	}); err != nil {
		t.Fatalf("failed to create source-only partial index: %v", err)
	}

	// Target-only index.
	if _, err := targetDB.Collection("items").Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "tgtOnly", Value: int32(1)}},
		Options: options.Index().SetName("tgt_only_1"),
	}); err != nil {
		t.Fatalf("failed to create target-only index: %v", err)
	}

	// Matching index on the "same" collection.
	sameModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "k", Value: int32(1)}},
		Options: options.Index().SetName("same_idx"),
	}
	if _, err := sourceDB.Collection("same").Indexes().CreateOne(ctx, sameModel); err != nil {
		t.Fatalf("failed to create source same index: %v", err)
	}
	if _, err := targetDB.Collection("same").Indexes().CreateOne(ctx, sameModel); err != nil {
		t.Fatalf("failed to create target same index: %v", err)
	}

	baseArgs := []string{
		"--source.uri", uri,
		"--target.uri", uri,
		"--source.db", "source_db",
		"--target.db", "target_db",
		"--source.filter", `{"tag":"keep"}`,
		"--target.filter", `{"tag":"keep"}`,
	}

	t.Run("reports counts and all index branches", func(t *testing.T) {
		out := runMainCapture(t, baseArgs...)
		wants := []string{
			"Collection: items",
			"Collection: same",
			"Document Count | Match: Mismatch (Source: 2, Target: 1)",
			"match_1",
			"Match: Match",
			"mismatch_1",
			"Mismatch (Key mismatch",
			"tgt_only_1",
			"Mismatch (Not in Source)",
			"src_only_1",
			"src_only_partial",
			"Mismatch (Not in Target)",
			"Create Index Statement",
			`unique: true`,
			`sparse: true`,
			`expireAfterSeconds: 3600`,
			`partialFilterExpression: {"active":true}`,
			`collation: {"locale":"en"`,
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("output missing %q\noutput:\n%s", want, out)
			}
		}
	})

	t.Run("hide-matching with compare-only-index", func(t *testing.T) {
		args := append([]string{}, baseArgs...)
		args = append(args, "--hide-matching", "--compare-only-index")
		out := runMainCapture(t, args...)
		for _, unwanted := range []string{"Document Count", "Index: match_1", "same_idx"} {
			if strings.Contains(out, unwanted) {
				t.Errorf("output should not contain %q when matching entries hidden\noutput:\n%s", unwanted, out)
			}
		}
		for _, want := range []string{"mismatch_1", "tgt_only_1", "src_only_1", "src_only_partial"} {
			if !strings.Contains(out, want) {
				t.Errorf("output missing mismatch %q\noutput:\n%s", want, out)
			}
		}
	})

	t.Run("force-create-index fixes target", func(t *testing.T) {
		args := append([]string{}, baseArgs...)
		args = append(args, "--compare-only-index", "--force-create-index")
		out := runMainCapture(t, args...)
		for _, want := range []string{
			"Dropped index 'mismatch_1'",
			"Created index 'mismatch_1'",
			"Dropped index 'tgt_only_1'",
			"Created index 'src_only_1'",
			"Created index 'src_only_partial'",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output missing %q\noutput:\n%s", want, out)
			}
		}

		sourceMap := getIndexMap(ctx, sourceDB, "items")
		targetMap := getIndexMap(ctx, targetDB, "items")
		if _, ok := targetMap["tgt_only_1"]; ok {
			t.Error("target-only index was not dropped")
		}
		for _, name := range []string{"mismatch_1", "src_only_1", "src_only_partial"} {
			sourceIndex, ok := sourceMap[name]
			if !ok {
				t.Fatalf("source index %q missing", name)
			}
			targetIndex, ok := targetMap[name]
			if !ok {
				t.Fatalf("target index %q was not created", name)
			}
			if reasons := compareIndexes(sourceIndex, targetIndex); len(reasons) != 0 {
				t.Errorf("index %q still differs after force create: %v", name, reasons)
			}
		}
	})

	t.Run("createIndexFromModel warning paths", func(t *testing.T) {
		warnDB := client.Database("warn_db")
		logOutput := runWithLogCapture(t, func() {
			createIndexFromModel(ctx, warnDB, "items", bson.D{{Key: "name", Value: "missing_key"}})
			createIndexFromModel(ctx, warnDB, "items", bson.D{
				{Key: "key", Value: bson.D{{Key: "a", Value: int32(1)}}},
				{Key: "name", Value: "bad_expire"},
				{Key: "expireAfterSeconds", Value: "not-a-number"},
			})
			canceledCtx, cancel := context.WithCancel(ctx)
			cancel()
			dropIndex(canceledCtx, warnDB, "items", "does_not_exist")
		})
		for _, want := range []string{
			"Could not determine index keys",
			"Could not convert expireAfterSeconds",
			"Failed to drop index 'does_not_exist'",
		} {
			if !strings.Contains(logOutput, want) {
				t.Errorf("log missing %q\nlog:\n%s", want, logOutput)
			}
		}
	})
}

func runWithLogCapture(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	origWriter := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	defer func() {
		log.SetOutput(origWriter)
		log.SetFlags(origFlags)
	}()
	fn()
	return buf.String()
}
