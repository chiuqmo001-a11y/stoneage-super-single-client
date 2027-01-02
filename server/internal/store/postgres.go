// PostgreSQL implementation for Neon. SQLite remains the local/development backend.
package store
import("context";"crypto/subtle";"database/sql";"errors";"fmt";"strings";"time";_ "github.com/jackc/pgx/v5/stdlib")
const postgresSchema = `
CREATE TABLE IF NOT EXISTS accounts (
 id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL, pass_hash BYTEA NOT NULL,
 pass_salt BYTEA NOT NULL DEFAULT ''::bytea, created_at BIGINT NOT NULL,
 secret BYTEA NOT NULL DEFAULT ''::bytea
);
CREATE UNIQUE INDEX IF NOT EXISTS accounts_name_lower ON accounts (lower(name));
CREATE TABLE IF NOT EXISTS characters (
 id BIGSERIAL PRIMARY KEY, account_id BIGINT NOT NULL REFERENCES accounts(id),
 name TEXT NOT NULL UNIQUE, sprite INTEGER NOT NULL, level INTEGER NOT NULL DEFAULT 1,
 hometown INTEGER NOT NULL, floor INTEGER NOT NULL, x INTEGER NOT NULL, y INTEGER NOT NULL,
 dir INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0, created_at BIGINT NOT NULL,
 face INTEGER NOT NULL DEFAULT 30000, vital INTEGER NOT NULL DEFAULT 10,
 str INTEGER NOT NULL DEFAULT 10, tgh INTEGER NOT NULL DEFAULT 0, dex INTEGER NOT NULL DEFAULT 0,
 earth INTEGER NOT NULL DEFAULT 10, water INTEGER NOT NULL DEFAULT 0, fire INTEGER NOT NULL DEFAULT 0,
 wind INTEGER NOT NULL DEFAULT 0, charm INTEGER NOT NULL DEFAULT 60, logins INTEGER NOT NULL DEFAULT 0,
 exp INTEGER NOT NULL DEFAULT 0, dp INTEGER NOT NULL DEFAULT 0, trans INTEGER NOT NULL DEFAULT 0,
 hp INTEGER NOT NULL DEFAULT -1, mp INTEGER NOT NULL DEFAULT 100, points INTEGER NOT NULL DEFAULT 0,
 gold INTEGER NOT NULL DEFAULT 0, items TEXT NOT NULL DEFAULT '', elder INTEGER NOT NULL DEFAULT -1,
 savepoints BIGINT NOT NULL DEFAULT 0, fame INTEGER NOT NULL DEFAULT 0, pool TEXT NOT NULL DEFAULT '',
 endevent TEXT NOT NULL DEFAULT '', nowevent TEXT NOT NULL DEFAULT '', pets TEXT NOT NULL DEFAULT '',
 magic TEXT NOT NULL DEFAULT '', addexp TEXT NOT NULL DEFAULT '', pig INTEGER NOT NULL DEFAULT 0,
 addressbook TEXT NOT NULL DEFAULT '', family TEXT NOT NULL DEFAULT '', luck INTEGER NOT NULL DEFAULT 0,
 luck_time BIGINT NOT NULL DEFAULT 0, trans_eq INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS characters_account ON characters(account_id, deleted);
CREATE TABLE IF NOT EXISTS dengon (board TEXT NOT NULL, id INTEGER NOT NULL, text TEXT NOT NULL, PRIMARY KEY(board,id));
CREATE TABLE IF NOT EXISTS mails (id BIGSERIAL PRIMARY KEY, to_char BIGINT NOT NULL, body TEXT NOT NULL, created_at BIGINT NOT NULL);
CREATE TABLE IF NOT EXISTS families (id INTEGER PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS kv (key TEXT PRIMARY KEY, value TEXT NOT NULL);
-- Friend-card exchange is stored separately from the legacy AddressBook character field.
CREATE TABLE IF NOT EXISTS friend_requests (
 from_char BIGINT NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 to_char BIGINT NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 created_at BIGINT NOT NULL,
 PRIMARY KEY(from_char,to_char), CHECK(from_char <> to_char)
);
CREATE INDEX IF NOT EXISTS friend_requests_to ON friend_requests(to_char,created_at);
CREATE TABLE IF NOT EXISTS friends (
 char_low BIGINT NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 char_high BIGINT NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
 created_at BIGINT NOT NULL,
 PRIMARY KEY(char_low,char_high), CHECK(char_low < char_high)
);
CREATE INDEX IF NOT EXISTS friends_high ON friends(char_high,char_low);
CREATE TABLE IF NOT EXISTS offline_training (char_id BIGINT PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE, session_id TEXT NOT NULL, started_at BIGINT NOT NULL, snapshot TEXT NOT NULL, status TEXT NOT NULL, settled_at BIGINT NOT NULL DEFAULT 0);
`;

type postgresStore struct { db *pgDB }
type pgDB struct { db *sql.DB }
type pgTx struct { tx *sql.Tx }

// pgPlaceholders 將 SQLite 風格的 ? 參數轉成 PostgreSQL $1、$2。
// SQL 字串、識別字、註解與 dollar-quoted 區塊中的問號都必須原樣保留。
func pgPlaceholders(q string) string {
 const (
  normal = iota
  singleQuote
  doubleQuote
  lineComment
  blockComment
  dollarQuote
 )
 var b strings.Builder
 b.Grow(len(q) + 16)
 state, n, blockDepth := normal, 1, 0
 dollarTag := ""
 for i := 0; i < len(q); {
  c := q[i]
  switch state {
  case normal:
   if c == '\'' { state = singleQuote; b.WriteByte(c); i++; continue }
   if c == '"' { state = doubleQuote; b.WriteByte(c); i++; continue }
   if c == '-' && i+1 < len(q) && q[i+1] == '-' {
    state = lineComment; b.WriteString("--"); i += 2; continue
   }
   if c == '/' && i+1 < len(q) && q[i+1] == '*' {
    state, blockDepth = blockComment, 1; b.WriteString("/*"); i += 2; continue
   }
   if c == '$' {
    j := i+1
    for j < len(q) && (q[j] == '_' || q[j] >= 'a' && q[j] <= 'z' || q[j] >= 'A' && q[j] <= 'Z' || q[j] >= '0' && q[j] <= '9') { j++ }
    if j < len(q) && q[j] == '$' {
     tag := q[i:j+1]
     valid := j == i+1 || !(q[i+1] >= '0' && q[i+1] <= '9')
     if valid {
      dollarTag = tag; state = dollarQuote; b.WriteString(tag); i = j+1; continue
     }
    }
   }
   if c == '?' { fmt.Fprintf(&b, "$%d", n); n++; i++; continue }
   b.WriteByte(c); i++
  case singleQuote:
   b.WriteByte(c); i++
   if c == '\\' && i < len(q) { b.WriteByte(q[i]); i++; continue }
   if c == '\'' {
    if i < len(q) && q[i] == '\'' { b.WriteByte(q[i]); i++ } else { state = normal }
   }
  case doubleQuote:
   b.WriteByte(c); i++
   if c == '"' {
    if i < len(q) && q[i] == '"' { b.WriteByte(q[i]); i++ } else { state = normal }
   }
  case lineComment:
   b.WriteByte(c); i++
   if c == '\n' { state = normal }
  case blockComment:
   if c == '/' && i+1 < len(q) && q[i+1] == '*' {
    b.WriteString("/*"); i += 2; blockDepth++; continue
   }
   if c == '*' && i+1 < len(q) && q[i+1] == '/' {
    b.WriteString("*/"); i += 2; blockDepth--; if blockDepth == 0 { state = normal }; continue
   }
   b.WriteByte(c); i++
  case dollarQuote:
   if strings.HasPrefix(q[i:], dollarTag) {
    b.WriteString(dollarTag); i += len(dollarTag); state = normal; dollarTag = ""; continue
   }
   b.WriteByte(c); i++
  }
 }
 return b.String()
}
func (p *pgDB) ExecContext(c context.Context,q string,a ...any)(sql.Result,error){return p.db.ExecContext(c,pgPlaceholders(q),a...)}
func (p *pgDB) QueryContext(c context.Context,q string,a ...any)(*sql.Rows,error){return p.db.QueryContext(c,pgPlaceholders(q),a...)}
func (p *pgDB) QueryRowContext(c context.Context,q string,a ...any)*sql.Row{return p.db.QueryRowContext(c,pgPlaceholders(q),a...)}
func (p *pgDB) BeginTx(c context.Context,o *sql.TxOptions)(*pgTx,error){t,e:=p.db.BeginTx(c,o);if e!=nil{return nil,e};return &pgTx{tx:t},nil}
func (p *pgDB) Close()error{return p.db.Close()}
func (p *pgTx) ExecContext(c context.Context,q string,a ...any)(sql.Result,error){return p.tx.ExecContext(c,pgPlaceholders(q),a...)}
func (p *pgTx) QueryContext(c context.Context,q string,a ...any)(*sql.Rows,error){return p.tx.QueryContext(c,pgPlaceholders(q),a...)}
func (p *pgTx) QueryRowContext(c context.Context,q string,a ...any)*sql.Row{return p.tx.QueryRowContext(c,pgPlaceholders(q),a...)}
func (p *pgTx) Commit()error{return p.tx.Commit()}
func (p *pgTx) Rollback()error{return p.tx.Rollback()}
func OpenPostgres(url string) (Store, error) {
 db, err := sql.Open("pgx", url)
 if err != nil { return nil, err }
 db.SetMaxOpenConns(10)
 db.SetMaxIdleConns(2)
 db.SetConnMaxLifetime(5 * time.Minute)

 // Neon Free can suspend idle compute. Bound startup checks so an unavailable
 // endpoint cannot leave the Render service stuck in an endless boot.
 pingCtx, cancelPing := context.WithTimeout(context.Background(), 15*time.Second)
 defer cancelPing()
 if err = db.PingContext(pingCtx); err != nil {
  _ = db.Close()
  return nil, fmt.Errorf("连接 Neon PostgreSQL（15 秒逾时）：%w", err)
 }

 schemaCtx, cancelSchema := context.WithTimeout(context.Background(), 30*time.Second)
 defer cancelSchema()
 for _, statement := range strings.Split(postgresSchema, ";") {
  statement = strings.TrimSpace(statement)
  if statement == "" { continue }
  if _, err = db.ExecContext(schemaCtx, statement); err != nil {
   _ = db.Close()
   return nil, fmt.Errorf("建立 PostgreSQL 表結構（30 秒逾時）：%w", err)
  }
 }
 return &postgresStore{db: &pgDB{db: db}}, nil
}
func(s *postgresStore)IsPostgres()bool{return true}

func (s *postgresStore) CreateAccount(ctx context.Context,name,password,secret string)(Account,error){
 var a Account
 err:=s.db.QueryRowContext(ctx,`INSERT INTO accounts(name,pass_hash,pass_salt,secret,created_at) VALUES(?,?,?,?,?) RETURNING id`,name,passwordKey(password),[]byte{},passwordKey(secret),time.Now().Unix()).Scan(&a.ID)
 if err!=nil {if isUnique(err){return Account{},ErrExists};return Account{},err};a.Name=name;return a,nil
}

func (s *postgresStore) ResetPassword(ctx context.Context, name, secret, password string) error {
	var id int64
	var stored []byte
	err := s.db.QueryRowContext(ctx, `SELECT id, secret FROM accounts WHERE lower(name) = lower(?)`, name).Scan(&id, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBadLogin
	}
	if err != nil {
		return err
	}
	if len(stored) == 0 {
		return ErrNoSecret
	}
	if subtle.ConstantTimeCompare(stored, passwordKey(secret)) != 1 {
		return ErrBadLogin
	}
	_, err = s.db.ExecContext(ctx, `UPDATE accounts SET pass_hash = ?, pass_salt = decode('', 'hex') WHERE id = ?`, passwordKey(password), id)
	return err
}

// AccountInfo 是账号的基本资料。


func (s *postgresStore) AccountInfo(ctx context.Context, id int64) (AccountInfo, error) {
	var a AccountInfo
	var created int64
	var secret []byte
	err := s.db.QueryRowContext(ctx, `SELECT name, created_at, secret FROM accounts WHERE id = ?`, id).Scan(&a.Name, &created, &secret)
	if err != nil {
		return a, err
	}
	a.CreatedAt = time.Unix(created, 0)
	a.HasSecret = len(secret) > 0
	return a, nil
}

func (s *postgresStore) SetPassword(ctx context.Context, name, password string) error {
	return s.setAccountField(ctx, "pass_hash", name, passwordKey(password))
}

func (s *postgresStore) SetSecret(ctx context.Context, name, secret string) error {
	return s.setAccountField(ctx, "secret", name, passwordKey(secret))
}

func (s *postgresStore) setAccountField(ctx context.Context, col, name string, v []byte) error {
	res, err := s.db.ExecContext(ctx, `UPDATE accounts SET `+col+` = ? WHERE lower(name) = lower(?)`, v, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrBadLogin
	}
	return nil
}

func (s *postgresStore) AccountExists(ctx context.Context, name string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE lower(name) = lower(?)`, name).Scan(&n)
	return n > 0, err
}

func (s *postgresStore) Authenticate(ctx context.Context, name, password string) (Account, error) {

	var a Account
	var hash, salt []byte
	err := s.db.QueryRowContext(ctx, `SELECT id, name, pass_hash, pass_salt FROM accounts WHERE lower(name) = lower(?)`, name).
		Scan(&a.ID, &a.Name, &hash, &salt)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrBadLogin
	}
	if err != nil {
		return Account{}, err
	}
	_ = salt // 旧版（PBKDF2）的账号：hash 是 32 字节的派生值、salt 非空，对不上 MD5，只能重新注册
	if subtle.ConstantTimeCompare(hash, passwordKey(password)) != 1 {
		return Account{}, ErrBadLogin
	}
	return a, nil
}





func (s *postgresStore) ListCharacters(ctx context.Context, accountID int64) ([]Character, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+charCols+` FROM characters WHERE account_id = ? AND deleted = 0 ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Character{}
	for rows.Next() {
		c, err := scanChar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *postgresStore) CreateCharacter(ctx context.Context,c Character)(Character,error){
 if c.HP<=0{c.HP=-1};if c.MP<=0{c.MP=100};c.Elder=c.Hometown
 err:=s.db.QueryRowContext(ctx,`INSERT INTO characters(account_id,name,sprite,level,hometown,floor,x,y,dir,created_at,face,vital,str,tgh,dex,earth,water,fire,wind,charm,logins,exp,dp,trans,hp,mp,points,gold,items,elder,savepoints,fame,pool,endevent,nowevent,pets,magic,addexp,pig,addressbook,family,luck,luck_time,trans_eq)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`,
 c.AccountID,c.Name,c.Sprite,c.Level,c.Hometown,c.Floor,c.X,c.Y,c.Dir,time.Now().Unix(),c.Face,c.Vital,c.Str,c.Tgh,c.Dex,c.Earth,c.Water,c.Fire,c.Wind,c.Charm,c.Logins,c.Exp,c.DP,c.Trans,c.HP,c.MP,c.Points,c.Gold,c.Items,c.Elder,c.SavePoints,c.Fame,c.Pool,c.EndEvents,c.NowEvents,c.Pets,c.Magic,c.AddExp,c.Pig,c.AddressBook,c.Family,c.Luck,c.LuckTime,c.TransEq).Scan(&c.ID)
 if err!=nil{if isUnique(err){return Character{},ErrExists};return Character{},err};return c,nil
}

// DeleteCharacter 只做标记删除；名字释放出来给别人用。
func (s *postgresStore) DeleteCharacter(ctx context.Context, accountID, charID int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE characters SET deleted = 1, name = name || '#' || id WHERE id = ? AND account_id = ? AND deleted = 0`, charID, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *postgresStore) GetCharacter(ctx context.Context, accountID, charID int64) (Character, error) {
	c, err := scanChar(s.db.QueryRowContext(ctx, `SELECT `+charCols+` FROM characters WHERE id = ? AND account_id = ? AND deleted = 0`, charID, accountID))
	if errors.Is(err, sql.ErrNoRows) {
		return Character{}, ErrNotFound
	}
	return c, err
}

func (s *postgresStore) SavePosition(ctx context.Context, charID int64, floor, x, y, dir int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE characters SET floor = ?, x = ?, y = ?, dir = ? WHERE id = ?`, floor, x, y, dir, charID)
	return err
}

func (s *postgresStore) AddLogin(ctx context.Context, charID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE characters SET logins = logins + 1 WHERE id = ?`, charID)
	return err
}

func (s *postgresStore) AllCharacters(ctx context.Context) ([]Character, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+charCols+` FROM characters WHERE deleted = 0 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Character{}
	for rows.Next() {
		c, err := scanChar(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *postgresStore) SaveExpPets(ctx context.Context, charID int64, exp int, pets string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE characters SET exp=?, pets=? WHERE id = ?`, exp, pets, charID)
	return err
}

// progressSQL 是存角色数值的那句 UPDATE（34 栏），progressArgs 是它的参数；三种存法共用，加栏位只改这里。




func (s *postgresStore) SaveProgress(ctx context.Context, c Character) error {
	_, err := s.db.ExecContext(ctx, progressSQL, progressArgs(c)...)
	return err
}

func (s *postgresStore) DengonMaxID(ctx context.Context, board string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM dengon WHERE board = ?`, board).Scan(&n)
	return n, err
}

func (s *postgresStore) DengonPosts(ctx context.Context, board string, fromID, toID int) (map[int]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, text FROM dengon WHERE board = ? AND id BETWEEN ? AND ?`, board, fromID, toID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var id int
		var t string
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// AddDengon 写入下一个编号，并删掉超出 DengonKeep 的旧留言（原版环形档案会被覆盖）。
// 取编号、写入、删旧的包在同一个交易里：几条线路同时贴同一块板也不会撞编号。
func (s *postgresStore) AddDengon(ctx context.Context, board, text string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	var lockResult any
	if err := tx.QueryRowContext(ctx, `SELECT pg_advisory_xact_lock(hashtext(?))`, board).Scan(&lockResult); err != nil { return 0, err }
	defer func() { _ = tx.Rollback() }()
	var id int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM dengon WHERE board = ?`, board).Scan(&id); err != nil {
		return 0, err
	}
	id++
	if _, err := tx.ExecContext(ctx, `INSERT INTO dengon(board, id, text) VALUES(?,?,?)`, board, id, text); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM dengon WHERE board = ? AND id <= ?`, board, id-DengonKeep); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *postgresStore) BackupTo(ctx context.Context,dst string)error{return errors.New("PostgreSQL 不支援本機 SQLite 快照；Neon 備份/匯出需另行處理")}

func (s *postgresStore) Close() error { return s.db.Close() }



// DuelRow 是强者表的一行。


func (s *postgresStore) DuelRanking(ctx context.Context, start, n int) ([]DuelRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.name, c.level, c.dp,
		(SELECT COUNT(*) FROM characters d WHERE d.deleted = 0 AND d.dp > c.dp)
		FROM characters c WHERE c.deleted = 0 ORDER BY c.dp DESC, c.id LIMIT ? OFFSET ?`, n, start)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DuelRow
	for rows.Next() {
		var r DuelRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Level, &r.DP, &r.Rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *postgresStore) DuelRank(ctx context.Context, charID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM characters d WHERE d.deleted = 0 AND
		(d.dp > (SELECT dp FROM characters WHERE id = ?) OR d.dp = (SELECT dp FROM characters WHERE id = ?) AND d.id < ?)`,
		charID, charID, charID).Scan(&n)
	return n, err
}

func (s *postgresStore) LoadFamilies(ctx context.Context) (map[int]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, data FROM families`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]string{}
	for rows.Next() {
		var id int
		var d string
		if err := rows.Scan(&id, &d); err != nil {
			return nil, err
		}
		out[id] = d
	}
	return out, rows.Err()
}

func (s *postgresStore) SaveFamily(ctx context.Context, id int, data string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO families(id, data) VALUES(?, ?) ON CONFLICT(id) DO UPDATE SET data = excluded.data`, id, data)
	return err
}

func (s *postgresStore) DeleteFamily(ctx context.Context, id int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM families WHERE id = ?`, id)
	return err
}

// GetKV 回传 key 的值，没有时回空字串。
func (s *postgresStore) GetKV(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *postgresStore) PutKV(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO kv(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *postgresStore) SaveProgressAndKV(ctx context.Context, c Character, kvs map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, progressSQL, progressArgs(c)...); err != nil {
		return err
	}
	for k, v := range kvs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO kv(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *postgresStore) SaveProgressesAndKV(ctx context.Context, kvs map[string]string, chars ...Character) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, c := range chars {
		if _, err := tx.ExecContext(ctx, progressSQL, progressArgs(c)...); err != nil {
			return err
		}
	}
	for k, v := range kvs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO kv(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Friend-card persistence (PostgreSQL / Neon).
func (s *postgresStore) FindCharacterByName(ctx context.Context,name string)(FriendCard,error){
 var f FriendCard;err:=s.db.QueryRowContext(ctx,`SELECT id,name FROM characters WHERE deleted=0 AND lower(name)=lower(?)`,strings.TrimSpace(name)).Scan(&f.ID,&f.Name)
 if errors.Is(err,sql.ErrNoRows){return FriendCard{},ErrNotFound};return f,err
}
func (s *postgresStore) CreateFriendRequest(ctx context.Context,fromID,toID int64)error{
 if fromID==toID{return ErrNotFound}
 var count int;if err:=s.db.QueryRowContext(ctx,`SELECT count(*) FROM characters WHERE deleted=0 AND id IN (?,?)`,fromID,toID).Scan(&count);err!=nil{return err};if count!=2{return ErrNotFound}
 lo,hi:=fromID,toID;if lo>hi{lo,hi=hi,lo};var exists int
 if err:=s.db.QueryRowContext(ctx,`SELECT count(*) FROM friends WHERE char_low=? AND char_high=?`,lo,hi).Scan(&exists);err!=nil{return err};if exists>0{return ErrExists}
 if err:=s.db.QueryRowContext(ctx,`SELECT count(*) FROM friend_requests WHERE (from_char=? AND to_char=?) OR (from_char=? AND to_char=?)`,fromID,toID,toID,fromID).Scan(&exists);err!=nil{return err};if exists>0{return ErrExists}
 _,err:=s.db.ExecContext(ctx,`INSERT INTO friend_requests(from_char,to_char,created_at) VALUES(?,?,?)`,fromID,toID,time.Now().Unix());if err!=nil && strings.Contains(strings.ToLower(err.Error()),"duplicate"){return ErrExists};return err
}
func (s *postgresStore) IncomingFriendRequests(ctx context.Context,id int64)([]FriendCard,error){
 rows,err:=s.db.QueryContext(ctx,`SELECT c.id,c.name FROM friend_requests r JOIN characters c ON c.id=r.from_char WHERE r.to_char=? AND c.deleted=0 ORDER BY r.created_at`,id);if err!=nil{return nil,err};defer rows.Close()
 out:=[]FriendCard{};for rows.Next(){var f FriendCard;if err=rows.Scan(&f.ID,&f.Name);err!=nil{return nil,err};out=append(out,f)};return out,rows.Err()
}
func (s *postgresStore) ListFriends(ctx context.Context,id int64)([]FriendCard,error){
 rows,err:=s.db.QueryContext(ctx,`SELECT c.id,c.name FROM friends f JOIN characters c ON c.id=CASE WHEN f.char_low=? THEN f.char_high ELSE f.char_low END WHERE (f.char_low=? OR f.char_high=?) AND c.deleted=0 ORDER BY c.name`,id,id,id);if err!=nil{return nil,err};defer rows.Close()
 out:=[]FriendCard{};for rows.Next(){var f FriendCard;if err=rows.Scan(&f.ID,&f.Name);err!=nil{return nil,err};out=append(out,f)};return out,rows.Err()
}
func (s *postgresStore) AcceptFriendRequest(ctx context.Context,id,fromID int64)error{
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 res,err:=tx.ExecContext(ctx,`DELETE FROM friend_requests WHERE from_char=? AND to_char=?`,fromID,id);if err!=nil{return err};n,_:=res.RowsAffected();if n==0{return ErrNotFound}
 lo,hi:=fromID,id;if lo>hi{lo,hi=hi,lo};if _,err=tx.ExecContext(ctx,`INSERT INTO friends(char_low,char_high,created_at) VALUES(?,?,?) ON CONFLICT(char_low,char_high) DO NOTHING`,lo,hi,time.Now().Unix());err!=nil{return err};return tx.Commit()
}
func (s *postgresStore) RejectFriendRequest(ctx context.Context,id,fromID int64)error{
 res,err:=s.db.ExecContext(ctx,`DELETE FROM friend_requests WHERE from_char=? AND to_char=?`,fromID,id);if err!=nil{return err};n,_:=res.RowsAffected();if n==0{return ErrNotFound};return nil
}
func (s *postgresStore) RemoveFriend(ctx context.Context,id,other int64)error{
 lo,hi:=id,other;if lo>hi{lo,hi=hi,lo};_,err:=s.db.ExecContext(ctx,`DELETE FROM friends WHERE char_low=? AND char_high=?`,lo,hi);return err
}

func (s *postgresStore) SaveMultiProgress(ctx context.Context, chars ...Character) error {
	if len(chars) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, c := range chars {
		if _, err := tx.ExecContext(ctx, progressSQL, progressArgs(c)...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

