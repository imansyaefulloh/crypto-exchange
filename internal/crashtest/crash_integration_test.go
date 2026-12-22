//go:build integration

// Package crashtest kills the real programs and checks that no money is lost.
package crashtest

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	exchangev1 "crypto-exchange/gen/exchange/v1"
	"crypto-exchange/internal/engine"
	"crypto-exchange/internal/engine/runner"
	"crypto-exchange/internal/ledger"
	"crypto-exchange/internal/markets"
	"crypto-exchange/internal/platform"
	"crypto-exchange/internal/testkit"
)

const (
	users    = 5
	deposits = 1500
	duration = 8 * time.Second
	token    = "test"
)

var binaries = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "crashtest")
	if err != nil {
		return "", err
	}
	out, err := exec.Command("go", "build", "-o", dir, "crypto-exchange/cmd/engine", "crypto-exchange/cmd/worker").CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%w: %s", err, out)
	}
	return dir, err
})

func TestMain(m *testing.M) {
	code := m.Run()
	if dir, err := binaries(); err == nil {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}

func TestCrash_LosesAndRepeatsNothing(t *testing.T) {
	seed := uint64(time.Now().UnixNano())
	t.Logf("seed %d", seed)
	random := rand.New(rand.NewPCG(seed, 0))
	dir, err := binaries()
	if err != nil {
		t.Fatal(err)
	}
	pool := testkit.Postgres(t)
	broker, topics := testkit.Kafka(t)
	client, err := platform.NewKafka(broker)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	env := []string{
		"KAFKA_BROKERS=" + broker, "TOPIC_PREFIX=" + strings.TrimSuffix(topics.Commands, "exchange.commands"),
		"DATABASE_URL=" + pool.Config().ConnString(), "SERVICE_TOKEN=" + token,
		"SNAPSHOT_DIR=" + t.TempDir(), "SNAPSHOT_SECONDS=1",
		"PUBLIC_URL=http://localhost", "SMTP_ADDR=127.0.0.1:1", "EMAIL_FROM=test@example.com",
	}
	engineAddr := freeAddr(t)
	programs := []*program{
		{path: filepath.Join(dir, "engine"), env: append(env, "METRICS_ADDR="+freeAddr(t), "GRPC_ADDR="+engineAddr)},
		{path: filepath.Join(dir, "worker"), env: append(env, "METRICS_ADDR="+freeAddr(t), "ENGINE_ADDR="+engineAddr)},
	}
	for _, p := range programs {
		p.start(t)
		defer p.kill()
	}

	// Send deposits and orders all the time, and some of them twice.
	commands := prepareCommands(t, pool, random)
	sent := make(chan error, 1)
	go func() {
		for _, cmd := range commands {
			if err := platform.Publish(t.Context(), client, topics.Commands, cmd); err != nil {
				sent <- err
				return
			}
			time.Sleep(duration / time.Duration(len(commands)))
		}
		sent <- nil
	}()

	// Meanwhile, kill the programs. SIGKILL gives them no chance to clean up.
	kills := 0
	for end := time.Now().Add(duration); time.Now().Before(end); kills++ {
		time.Sleep(time.Duration(50+random.IntN(600)) * time.Millisecond)
		p := programs[random.IntN(len(programs))]
		p.kill()
		p.start(t)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	t.Logf("%d commands, %d kills", len(commands), kills)
	last := lastOffset(t, client, topics.Commands)
	waitForWorker(t, pool, last, programs)

	calm, trades := replay(t, broker, topics, last)
	checkDatabase(t, pool, calm, trades)
	checkEngine(t, engineAddr, calm)
}

// prepareCommands saves pending deposits, like the API does, and returns their
// commands mixed with orders.
func prepareCommands(t *testing.T, pool *pgxpool.Pool, random *rand.Rand) []*exchangev1.Command {
	t.Helper()
	ids := make([]uuid.UUID, users)
	for i := range ids {
		if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash)
			VALUES (gen_random_uuid() || '@example.com', 'x') RETURNING id`).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	var commands []*exchangev1.Command
	for range deposits {
		user, amount := ids[random.IntN(users)], 1+random.Int64N(100_000_000)
		var id uuid.UUID
		if err := pool.QueryRow(t.Context(), `INSERT INTO deposits (user_id, idempotency_key, amount)
			VALUES ($1, gen_random_uuid(), $2) RETURNING id`, user, amount).Scan(&id); err != nil {
			t.Fatal(err)
		}
		cmd := &exchangev1.Command{UserId: user.String(), Action: &exchangev1.Command_Deposit{
			Deposit: &exchangev1.Deposit{DepositId: id.String(), Amount: amount},
		}}
		commands = append(commands, cmd)
		if random.IntN(10) == 0 {
			commands = append(commands, cmd)
		}
		commands = append(commands, randomOrder(random, ids[random.IntN(users)]))
		if random.IntN(10) == 0 {
			commands = append(commands, &exchangev1.Command{Action: &exchangev1.Command_IndexTick{IndexTick: &exchangev1.IndexTick{
				Prices: []*exchangev1.IndexPrice{{Symbol: "BTCUSDT-PERP", Price: 600_000 + random.Int64N(2001) - 1000}},
			}}})
		}
	}
	return commands
}

func randomOrder(random *rand.Rand, user uuid.UUID) *exchangev1.Command {
	o := &exchangev1.PlaceOrder{
		OrderId: uuid.NewV7().String(), Symbol: "BTCUSDT-PERP", Side: exchangev1.Side_SIDE_BUY, Type: exchangev1.OrderType_ORDER_TYPE_LIMIT,
		Price: 600_000 + random.Int64N(21) - 10, Qty: 1 + random.Int64N(5), ReduceOnly: random.IntN(5) == 0,
	}
	if random.IntN(2) == 0 {
		o.Side = exchangev1.Side_SIDE_SELL
	}
	return &exchangev1.Command{UserId: user.String(), Action: &exchangev1.Command_PlaceOrder{PlaceOrder: o}}
}

// replay applies the same commands in a calm engine, without any interruption.
func replay(t *testing.T, broker string, topics platform.Topics, last int64) (calm *engine.Engine, trades int) {
	t.Helper()
	reader, err := platform.NewKafka(broker, kgo.ConsumeTopics(topics.Commands), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	calm = engine.New(markets.Default())
	for calm.Offset() < last {
		for _, record := range reader.PollFetches(t.Context()).Records() {
			var cmd exchangev1.Command
			if err := proto.Unmarshal(record.Value, &cmd); err != nil {
				t.Fatal(err)
			}
			for _, ev := range calm.Apply(&cmd, record.Offset, record.Timestamp.UnixMilli()).GetEvents() {
				if ev.GetTrade() != nil {
					trades++
				}
			}
		}
	}
	return calm, trades
}

func checkDatabase(t *testing.T, pool *pgxpool.Pool, calm *engine.Engine, trades int) {
	t.Helper()
	if trades < 100 {
		t.Errorf("only %d trades happened, so this test proves little", trades)
	}
	problems, err := ledger.Compare(t.Context(), pool, runner.Balances(calm))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error("ledger:", p)
	}
	var completed, transactions, fills int
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM deposits WHERE status = 'completed'),
		(SELECT count(*) FROM ledger_transactions WHERE reason = 'deposit'), (SELECT count(*) FROM fills)`).Scan(&completed, &transactions, &fills); err != nil {
		t.Fatal(err)
	}
	if completed != deposits || transactions != deposits {
		t.Errorf("%d deposits completed with %d ledger transactions, want %d of both", completed, transactions, deposits)
	}
	if fills != 2*trades {
		t.Errorf("%d fills saved for %d trades", fills, trades)
	}
	t.Logf("%d trades", trades)
}

// checkEngine compares the engine that was killed many times with the calm one.
func checkEngine(t *testing.T, addr string, calm *engine.Engine) {
	t.Helper()
	conn, err := platform.DialGRPC(addr, token)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	got, err := exchangev1.NewEngineQueryServiceClient(conn).GetBalances(ctx, &exchangev1.GetBalancesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if want := runner.Balances(calm); !proto.Equal(got, want) {
		t.Errorf("the engine has %v\nwant %v", got, want)
	}
}

func lastOffset(t *testing.T, client *kgo.Client, topic string) int64 {
	t.Helper()
	// An empty command is refused by the engine, but it has a position.
	r := client.ProduceSync(t.Context(), &kgo.Record{Topic: topic, Value: []byte{}})
	if err := r.FirstErr(); err != nil {
		t.Fatal(err)
	}
	return r[0].Record.Offset
}

func waitForWorker(t *testing.T, pool *pgxpool.Pool, last int64, programs []*program) {
	t.Helper()
	var got int64
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		err := pool.QueryRow(t.Context(), "SELECT command_offset FROM event_progress").Scan(&got)
		if err == nil && got == last {
			return
		}
	}
	for _, p := range programs {
		t.Logf("%s:\n%s", p.path, p.tail())
	}
	t.Fatalf("the worker has saved command %d, want %d", got, last)
}

// program is one running service.
type program struct {
	path string
	env  []string
	cmd  *exec.Cmd
	log  bytes.Buffer
}

func (p *program) start(t *testing.T) {
	t.Helper()
	p.cmd = exec.Command(p.path)
	p.cmd.Env, p.cmd.Stderr = p.env, &p.log
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
}

func (p *program) kill() {
	_ = p.cmd.Process.Kill()
	_ = p.cmd.Wait()
}

func (p *program) tail() []byte {
	p.kill() // Nothing may write to the log while we read it.
	b := p.log.Bytes()
	return b[max(0, len(b)-1500):]
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}
