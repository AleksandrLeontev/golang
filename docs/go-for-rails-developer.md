# Go + Gin для опытного Rails-разработчика

Это практический разбор конструкций, которые встречаются в этом проекте и поначалу выглядят непривычно после Ruby/Rails. Примеры взяты из реального кода репозитория.

Документ можно читать последовательно, а разделы про типы, коллекции, Gin и Makefile использовать как справочник.

## 1. Главное отличие от Rails

Rails — это большой фреймворк с соглашениями: модель наследуется от `ApplicationRecord`, контроллер — от `ApplicationController`, фреймворк сам находит файлы, связывает модели и выполняет callbacks.

Go — компилируемый язык со статической типизацией и небольшим набором языковых конструкций. Gin — прежде всего HTTP-роутер и набор middleware, а не аналог всего Rails. Остальные части подключаются отдельно:

| Задача | В Rails | В этом проекте |
|---|---|---|
| HTTP и маршруты | Rails Router, controllers | Gin, `internal/httpapi` |
| Модели и SQL | Active Record | `sqlc` + `pgx`, обёртки `Store` |
| Миграции | Active Record migrations | `goose`, SQL-файлы |
| Зависимости | `Gemfile`, Bundler | `go.mod`, `go.sum` |
| Запуск команд | `rake`, `rails` | `make`, `go run`, `go build` |
| Конфигурация | `credentials`, `ENV`, dotenv | переменные окружения, `.env`, `internal/config` |
| HTML | ERB | `html/template` через Gin |
| Логи | Rails Logger | структурированный `log/slog` |

В Go связи обычно видны прямо в коде: `main` создаёт конфигурацию, пул соединений и сервер, а `NewServer` передаёт зависимости в обработчики. «Магии» по имени файла или метаклассов здесь нет.

Точка входа — [`cmd/server/main.go`](../cmd/server/main.go):

```go
func main() {
	appConfig := config.Load()
	logger := logging.New(appConfig)
	pool, err := db.Connect(context.Background(), appConfig.DatabaseURL, logger)
	if err != nil {
		// обработать ошибку
	}
	defer pool.Close()

	server := httpapi.NewServer(appConfig, pool, logger)
	err = server.Run(":" + appConfig.Port)
}
```

Фактический вызов `db.Connect` в проекте дополнительно принимает variadic-параметр `connectOptions...`; о нём ниже.

## 2. Как читать базовый синтаксис Go

### Объявление переменных

```go
var title string             // явно указан тип; начальное значение — ""
var count int = 3            // тип и значение
port := "8080"               // тип string выведен из значения
var databaseURL = "postgres://localhost/golang"
```

`:=` — короткое объявление, а не просто присваивание. Оно создаёт хотя бы одну новую переменную в текущей области видимости:

```go
pool, err := db.Connect(/* ... */)
if err != nil {
	return err
}
```

Если позже нужно создать `server`, но переиспользовать уже существующий `err`, короткое объявление разрешено, потому что `server` новая:

```go
server, err := httpapi.NewServer(appConfig, pool, logger)
```

Для обычного присваивания используется `=`:

```go
var err error
err = doSomething()
```

В отличие от Ruby, тип переменной после объявления не меняется:

```go
count := 1
count = "two" // ошибка компиляции
```

### Константы

```go
const maxImageSize = 5 << 20

const (
	PrincipalUser  = "user"
	PrincipalAgent = "agent"
)
```

`const` вычисляется на этапе компиляции. В него нельзя записать результат обычного вызова функции. Выражение `5 << 20` — побитовый сдвиг: `5 * 2^20`, то есть 5 МиБ.

Для последовательных целых констант часто используют `iota`:

```go
type State int

const (
	StatePending State = iota // 0
	StateRunning              // 1
	StateDone                 // 2
)
```

### Несколько возвращаемых значений

В Go функция часто возвращает результат и ошибку:

```go
foundUser, err := store.ByEmail(context, email)
if err != nil {
	return err
}
```

Это не массив и не исключение: у функции два отдельных результата. Их нельзя проигнорировать случайно — неиспользуемая локальная переменная вызывает ошибку компиляции.

Если значение действительно не нужно, используют пустой идентификатор `_`:

```go
_ = session.Save()
userID, _, err := someFunction()
```

`_` ничего не сохраняет. В примере с `session.Save` ошибка намеренно отброшена; важные ошибки так игнорировать не следует.

### `if`, `for`, `switch`

Скобки вокруг условия не нужны, фигурные скобки обязательны:

```go
if priority == "high" {
	// ...
}
```

Частый идиоматичный вариант — переменная живёт только внутри `if`:

```go
if err := transaction.Commit(context); err != nil {
	return err
}
```

Здесь сначала выполняется `Commit`, затем проверяется `err`.

В Go нет `while`: любой цикл записывается через `for`:

```go
for index := 0; index < len(items); index++ {
	// классический цикл
}

for index, item := range items {
	// перебор коллекции
}

for {
	// бесконечный цикл; выход через break или return
}
```

`switch` не требует `break`: неявного проваливания в следующий `case`, как в C, нет. Пример есть в `internal/queue/store.go` в функции `validAttribute`.

### Пакеты, импорты и видимость

Первая строка файла задаёт пакет:

```go
package user
```

Все `.go`-файлы одной директории обычно принадлежат одному пакету. Не нужно явно подключать соседний файл того же пакета: Go компилирует пакет целиком.

Импортируется пакет, а не класс или файл:

```go
import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang/internal/db/dbgen"
)
```

После импорта обращение идёт по имени пакета: `pgxpool.Pool`, `dbgen.New`, `errors.Is`.

- Имя с заглавной буквы (`Store`, `Create`, `Email`) экспортируется и доступно другим пакетам.
- Имя со строчной (`queries`, `syncRouting`, `credentials`) доступно только внутри пакета.
- Это не `public`/`private` методы класса: правило относится ко всем идентификаторам верхнего уровня и полям структур.
- `package main` с функцией `main()` — точка входа исполняемой программы.
- Пакеты под `internal/` нельзя импортировать извне разрешённого дерева модуля; это ограничение проверяет компилятор.

Неиспользуемый импорт — ошибка компиляции. Иногда пакет нужен только ради его `init()` или регистрации драйвера, тогда импорт записывают как `_ "image/png"`; примеры есть в `internal/httpapi/uploads.go`.

## 3. Указатели: `*` и `&`

Разберём строку из [`internal/user/user.go:30`](../internal/user/user.go#L30-L32):

```go
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{queries: dbgen.New(pool)}
}
```

Её можно прочитать так:

> Функция `NewStore` принимает указатель на пул соединений `pgxpool.Pool`, создаёт `Store`, получает адрес этого `Store` и возвращает указатель на него.

По частям:

- `pool *pgxpool.Pool` — параметр имеет тип «указатель на `pgxpool.Pool`». Передаётся не копия пула, а ссылка на существующий объект.
- `*Store` после списка параметров — функция возвращает указатель на `Store`.
- `Store{queries: dbgen.New(pool)}` — литерал структуры: создаётся значение `Store`, полю `queries` присваивается результат `dbgen.New(pool)`.
- `&Store{...}` — оператор взятия адреса: результатом будет `*Store`.

`*` здесь **не означает умножение**, а `&` здесь **не означает блок**, как в Ruby. Это операции над указателями.

### Что такое указатель

Значение `int` хранит само число. Значение `*int` хранит адрес числа в памяти:

```go
count := 42
countPointer := &count // *int: адрес переменной count

fmt.Println(*countPointer) // разыменование: напечатать 42
*countPointer = 43         // изменить count через указатель
```

Один и тот же символ `*` используется в трёх ролях, которые различаются по контексту:

```go
var countPointer *int // в типе: указатель на int
value := *countPointer // в выражении: взять значение по адресу
result := 2 * 3        // между числами: умножение
```

`&` в выражении берёт адрес:

```go
createdTask := Task{Title: "Разобраться в Go"}
taskPointer := &createdTask // *Task
```

Для доступа к полям не нужно писать `(*taskPointer).Title`: Go автоматически разыменовывает указатель, поэтому обычно пишут `taskPointer.Title`.

### Зачем здесь указатели

Все аргументы в Go передаются **по значению**, то есть копируются. Указатель тоже копируется, но копия указывает на тот же объект.

```go
func renameByValue(task Task) {
	task.Title = "Новое название" // меняется только копия
}

func renameByPointer(task *Task) {
	task.Title = "Новое название" // меняется исходный Task
}
```

Указатели используют, чтобы:

- разделить один объект между несколькими частями программы (`pgxpool.Pool`, `Server`, `Store`);
- разрешить методу менять ресивер;
- не копировать большую структуру;
- представить отсутствие значения через `nil`;
- вернуть объект, время жизни которого не ограничено вызовом функции.

Не нужно вручную освобождать такой объект: в Go есть сборщик мусора. Если возвращённый указатель «уходит» из функции, компилятор при необходимости размещает объект в куче — это называется escape analysis.

### `nil` и разыменование

Нулевое значение указателя — `nil`: он ни на что не указывает.

```go
var foundTask *Task // nil

if foundTask == nil {
	// задачи нет
}
```

Разыменование `nil` вызывает panic. Поэтому типичный контракт выглядит так:

```go
return nil, ErrNotFound // результата нет, есть ошибка
return &foundTask, nil  // результат есть, ошибки нет
```

Сначала проверяют `err`, и только при `err == nil` используют результат.

### Указатель как `NULL`/опциональное значение

В [`internal/db/dbgen/models.go`](../internal/db/dbgen/models.go):

```go
type Task struct {
	ImageUrl        *string
	AssignedAgentID *int64
}
```

Здесь:

- `nil` — SQL `NULL`, изображения или назначенного агента нет;
- указатель на `""` — строка существует, но пуста;
- указатель на `0` — число существует и равно нулю.

Это важнее, чем просто «ссылка»: `string` или `int64` сами по себе не могут быть `nil`.

Для чтения значения нужна проверка:

```go
if imageURL != nil {
	fmt.Println(*imageURL)
}
```

### `new` и `make`

```go
task := new(Task) // *Task, все поля имеют нулевые значения
```

`new(Type)` выделяет обнулённое значение и возвращает указатель. На практике чаще пишут `&Task{}`.

`make` нужен не для любых структур, а для инициализации срезов, map и каналов:

```go
tasks := make([]Task, 0, 10)
usersByID := make(map[int64]User)
messages := make(chan string)
```

## 4. Типы в Go

### Предопределённые простые типы

| Категория | Типы | Что важно |
|---|---|---|
| Логический | `bool` | Только `true` или `false`; пустая строка и `0` не считаются false |
| Строка | `string` | Неизменяемая последовательность байтов; обычно содержит UTF-8 |
| Целые со знаком | `int`, `int8`, `int16`, `int32`, `int64` | Размер `int` зависит от архитектуры; ID из Postgres здесь — `int64` |
| Целые без знака | `uint`, `uint8`, `uint16`, `uint32`, `uint64` | Не могут быть отрицательными |
| Адресный целый | `uintptr` | Целое представление адреса; для низкоуровневого кода, не замена указателю |
| Числа с плавающей точкой | `float32`, `float64` | Для денег обычно не используют из-за двоичного округления |
| Комплексные числа | `complex64`, `complex128` | Нужны в специальных вычислениях |
| Байт | `byte` | Алиас `uint8` |
| Символ Unicode | `rune` | Алиас `int32`, кодовая точка Unicode, не обязательно один видимый символ |

`len(text)` для строки возвращает число байтов, а не пользовательских символов. Для перебора кодовых точек используют `for _, character := range text`, где `character` имеет тип `rune`.

В Go нет неявного преобразования чисел разных типов:

```go
var count int = 3
var id int64 = int64(count) // явное преобразование
```

### Все основные категории типов

| Категория | Пример типа | Значение |
|---|---|---|
| Простые | `string`, `bool`, `int64` | Скалярные значения |
| Указатель | `*Task` | Адрес значения или `nil` |
| Массив | `[3]int` | Последовательность фиксированной длины |
| Срез | `[]Task` | Динамическое окно над массивом |
| Структура | `struct { ID int64 }` | Набор именованных полей |
| Функция | `func(string) error` | Функция как значение |
| Интерфейс | `error`, `io.Reader` | Набор требуемого поведения |
| Map | `map[string]string` | Хеш-таблица «ключ → значение» |
| Канал | `chan Task` | Типизированный обмен между goroutine |

Это исчерпывающие основные категории типов языка; конкретных именованных типов в пакетах может быть сколько угодно. Отдельно существует низкоуровневый `unsafe.Pointer`, который в обычном приложении не нужен.

### Собственные типы и алиасы

Новый определённый тип:

```go
type TaskPriority string

const TaskPriorityHigh TaskPriority = "high"
```

`TaskPriority` и `string` имеют одно представление, но это разные типы. Преобразование явное:

```go
priority := TaskPriority("high")
text := string(priority)
```

Так код не перепутает произвольную строку с приоритетом, хотя преобразование само по себе не проверяет допустимость значения — для этого есть `task.ValidPriority`.

Алиас записывается через `=`:

```go
type User = dbgen.User
```

Это **не новый тип**, а другое имя того же `dbgen.User`. В `internal/user` алиас позволяет писать `*user.User`, не дублируя сгенерированную структуру.

Полезные предопределённые алиасы и типы:

- `any` — алиас `interface{}`, значение любого типа;
- `byte` — алиас `uint8`;
- `rune` — алиас `int32`;
- `error` — предопределённый интерфейс с методом `Error() string`;
- `comparable` — ограничение для типов, которые можно сравнивать через `==`; применяется в generics.

### Нулевые значения

Если переменную объявили без инициализации, Go не оставляет в ней мусор:

```go
var count int          // 0
var enabled bool       // false
var title string       // ""
var foundTask *Task    // nil
var tasks []Task       // nil
var users map[int64]User // nil
var task Task          // структура с обнулёнными полями
```

`nil` бывает у указателей, срезов, map, функций, каналов и интерфейсов. У `int`, `string`, `bool`, массива и структуры `nil` нет.

Отсутствие значения лучше не путать с пустым значением: `nil`-срез и пустой срез часто ведут себя одинаково при переборе, но, например, в JSON могут стать `null` и `[]` соответственно.

## 5. `struct`: данные без класса

Структура похожа на объект с фиксированным набором полей, но не является классом Ruby:

```go
type Store struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}
```

Поля `pool` и `queries` начинаются со строчной буквы, поэтому другой пакет не может обратиться к ним напрямую.

Создание структуры:

```go
store := Store{
	pool:    pool,
	queries: dbgen.New(pool),
}
```

При таком синтаксисе имена полей видны явно. Вне пакета неэкспортируемые поля заполнить нельзя, поэтому предоставляется функция-конструктор `NewStore`.

`NewStore` — обычная функция, а не ключевое слово языка. Название `New...` — соглашение. Go сам не вызывает конструкторы и не имеет `initialize`, как Ruby.

Пустой литерал создаёт нулевую структуру:

```go
task := Task{} // Title == "", Done == false и так далее
```

### Теги полей

В моделях и HTTP-входе встречаются строки после типа поля:

```go
type credentials struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}
```

Это **struct tags** — метаданные, которые библиотеки читают через reflection:

- `json:"email"` — имя поля при кодировании/декодировании JSON;
- `binding:"required,email"` — правила валидации Gin;
- `form:"title"` — имя поля HTML-формы;
- `json:"-"` — никогда не включать поле в JSON;
- `omitempty` — пропускать пустое значение при сериализации.

Пример `json:"-"` особенно важен для `PasswordHash`: без тега Go по умолчанию сериализовал бы экспортируемое поле.

Сами теги ничего не делают — их интерпретирует конкретная библиотека.

### Встраивание

В `internal/auth/auth.go`:

```go
type Claims struct {
	UserID  int64 `json:"uid,omitempty"`
	Principal string `json:"principal"`
	jwt.RegisteredClaims
}
```

Последняя строка — встраивание без имени поля. Поля и методы `RegisteredClaims` продвигаются в `Claims`, поэтому можно написать:

```go
claims.RegisteredClaims = jwt.RegisteredClaims{/* ... */}
```

Это композиция с удобным доступом, **не наследование**. `Claims` не является подклассом `RegisteredClaims`.

## 6. Методы и ресиверы

```go
func (store *Store) ByID(context context.Context, id int64) (*User, error) {
	// ...
}
```

`(store *Store)` — ресивер метода. Метод принадлежит типу `Store`; остальные параметры идут после имени.

Вызов:

```go
foundUser, err := store.ByID(context, 42)
```

Примерное соответствие Ruby:

```ruby
store.by_id(42)
```

Но в Go тип ресивера известен на этапе компиляции, а методы нельзя добавить к чужому типу из другого пакета.

### Значение или указатель в ресивере

```go
func (store Store) ValueMethod()  { /* копия Store */ }
func (store *Store) PointerMethod() { /* исходный Store */ }
```

- `store Store` получает копию; изменения полей не попадут в исходное значение.
- `store *Store` получает адрес исходного объекта; такой метод может его менять.
- Pointer receiver также избегает копирования и обычно используется единообразно для всего типа.

Для адресуемого значения Go часто сам подставляет `&`:

```go
store := Store{}
store.PointerMethod() // Go может преобразовать в (&store).PointerMethod()
```

Метод `func (dbConfig DBConfig) URL(...)` в `internal/config` использует value receiver: конфигурация небольшая и метод только читает её.

Метод с pointer receiver можно вызвать на `nil`-указателе — компилятор это разрешит, но обращение к полю внутри приведёт к panic, если метод сам не обработает `nil`.

## 7. Массивы, срезы и map

### Массив

```go
numbers := [3]int{10, 20, 30}
```

Длина — часть типа: `[3]int` и `[4]int` разные типы. Присваивание и передача массива копируют весь массив. В прикладном коде массивы нужны заметно реже срезов.

### Срез

```go
tasks := []Task{}
tasks = append(tasks, createdTask)
```

`[]Task` — срез. Он содержит небольшой дескриптор: указатель на базовый массив, длину и ёмкость.

- `len(tasks)` — сколько элементов доступно;
- `cap(tasks)` — сколько помещается без выделения нового базового массива;
- `append` добавляет элементы и **возвращает срез**, который нужно сохранить;
- срезы могут разделять базовый массив, поэтому изменение элемента через один срез может быть видно через другой.

```go
details := make([]TagDetails, 0, len(tags))
for _, tag := range tags {
	details = append(details, TagDetails{Tag: tag})
}
```

Здесь `make([]TagDetails, 0, len(tags))` создаёт пустой срез с заранее зарезервированной ёмкостью.

Получить часть среза можно так:

```go
firstTwo := tasks[:2]
withoutFirst := tasks[1:]
```

Границы проверяются; выход за них вызывает panic.

### `range`

```go
for index, tag := range tags {
	fmt.Println(index, tag.Name)
}

for _, attribute := range attributes {
	// индекс не нужен
}
```

`range` копирует каждый элемент в переменную цикла. Если нужно изменить элемент исходного среза, обычно обращаются по индексу:

```go
for index := range tasks {
	tasks[index].Done = true
}
```

### Map

```go
attributesByTag := make(map[int64][]dbgen.TagAttribute)
attributesByTag[tagID] = append(attributesByTag[tagID], attribute)
```

Это аналог Ruby Hash с типами ключа и значения, зафиксированными на этапе компиляции.

Чтение отсутствующего ключа возвращает нулевое значение. Поэтому, если важно отличить «нет ключа» от «есть пустое значение», используют comma-ok:

```go
tag, ok := tagsByID[relation.TagID]
if ok {
	// ключ найден
}
```

Удаление:

```go
delete(tagsByID, tagID)
```

Map не гарантирует порядок перебора. `nil`-map можно читать, но запись в неё вызовет panic; перед записью используют `make` или литерал:

```go
data := gin.H{"status": "ok"}
```

`gin.H` — просто именованный тип `map[string]any`, удобный для JSON и данных шаблона.

Обычные map нельзя конкурентно читать и изменять без синхронизации; это не thread-safe Ruby Hash под GVL, а отдельная структура данных с race condition.

## 8. Ошибки вместо исключений

`error` — интерфейс:

```go
type error interface {
	Error() string
}
```

Обычный результат функции — `(Value, error)`, а не `raise`:

```go
createdTask, err := store.Create(context, userID, input)
if err != nil {
	return nil, err
}
return &createdTask, nil
```

`nil` в позиции ошибки означает успех.

### Сентинельные ошибки и `errors.Is`

В доменных пакетах заранее созданы ошибки:

```go
var ErrNotFound = errors.New("user not found")
```

Вызывающий код сравнивает их не по тексту, а через `errors.Is`:

```go
if errors.Is(err, task.ErrNotFound) {
	context.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
	return
}
```

`errors.Is` проходит по цепочке обёрнутых ошибок. Обернуть ошибку с добавлением контекста можно так:

```go
return fmt.Errorf("load task %d: %w", id, err)
```

Для этого используют именно `%w`, а не `%v`, иначе цепочка для `errors.Is` потеряется.

### `errors.As`

`errors.As` извлекает ошибку конкретного типа:

```go
var pgError *pgconn.PgError
if errors.As(err, &pgError) && pgError.Code == "23505" {
	return nil, ErrEmailTaken
}
```

В проекте так нарушение уникальности Postgres превращается в доменную `ErrEmailTaken`, чтобы HTTP-слой не зависел от драйвера БД.

### Panic — не замена `error`

`panic` используют для непредусмотренных сбоев, нарушенных инвариантов или ошибок программиста, а не для обычного «пользователь не найден».

В `setupRouter` установлен `gin.CustomRecovery`: panic в HTTP-обработчике логируется со стектрейсом, клиент получает 500, а весь сервер не падает. Recovery не отменяет необходимость нормально обрабатывать ожидаемые ошибки.

## 9. Интерфейсы, `any` и generics

### Неявная реализация интерфейса

```go
type Reader interface {
	Read(buffer []byte) (count int, err error)
}
```

Тип реализует интерфейс, если у него есть нужные методы. Не нужно писать `implements Reader` или наследоваться от абстрактного класса.

Например, `slogQueryTracer` в `internal/db/tracer.go` имеет методы `TraceQueryStart` и `TraceQueryEnd`, поэтому pgx может использовать его как `pgx.QueryTracer`.

Интерфейсы в Go часто небольшие и объявляются рядом с потребителем. `io.Reader`, `io.Writer`, `error`, `context.Context` и `http.Handler` — важные примеры из стандартной библиотеки.

Значение интерфейса динамически содержит конкретный тип и значение. Это ограниченная форма полиморфизма, а не отказ от статической типизации.

### `any`

`any` означает `interface{}` — в него можно поместить значение любого типа:

```go
var recovered any
var data map[string]any
```

Чтобы вернуть конкретный тип, используют type assertion:

```go
rawUserID := sessions.Default(context).Get("user_id")
userID, ok := rawUserID.(int64)
if !ok {
	// в интерфейсе не int64
}
```

Без comma-ok неудачное assertion вызовет panic:

```go
userID := rawUserID.(int64) // panic, если там другой тип
```

Type switch разбирает несколько вариантов; примеры есть в сгенерированных методах `Scan`:

```go
switch value := source.(type) {
case []byte:
	// value имеет тип []byte
case string:
	// value имеет тип string
default:
	// неизвестный тип
}
```

Формат `%T` в `fmt` печатает динамический тип значения.

`any` удобен на границах JSON, сессий и reflection, но не должен заменять конкретные типы в бизнес-логике: иначе ошибки снова переносятся из компиляции в runtime.

Отдельная тонкость: интерфейс с помещённым в него typed nil-указателем сам по себе может быть не равен `nil`. Поэтому лучше не использовать `any` там, где можно обойтись конкретным указателем или `error`.

### Generics

Go поддерживает параметры типов:

```go
func first[Value any](values []Value) (Value, bool) {
	if len(values) == 0 {
		var zero Value
		return zero, false
	}
	return values[0], true
}
```

`Value` — параметр типа, `any` — его ограничение. Generics полезны для обобщённых структур и алгоритмов, но не заменяют интерфейсы и не нужны для каждой повторяющейся функции.

## 10. Функции как значения, замыкания, `defer`, variadic

### Функция как тип

В `internal/db/db.go`:

```go
type Option func(*connectSettings)
```

Это новый тип функции, принимающей `*connectSettings` и ничего не возвращающей.

```go
func WithSQLSyntaxHighlight() Option {
	return func(settings *connectSettings) {
		settings.highlighter = newSQLHighlighter()
	}
}
```

Внутренняя функция — замыкание: функция как значение может захватывать переменные из окружающей области. В Ruby ближайший аналог — лямбда, но в Go тип аргументов и результата фиксирован.

### Variadic-параметр и `...`

```go
func Connect(parentContext context.Context, url string, logger *slog.Logger, options ...Option)
```

`options ...Option` означает «любое число аргументов типа `Option`». Внутри функции `options` имеет тип `[]Option`.

Передача существующего среза:

```go
db.Connect(parentContext, url, logger, connectOptions...)
```

Здесь `...` раскрывает срез в отдельные аргументы. Это не splat Ruby с абсолютно произвольными аргументами: типы всё равно проверяются.

### `defer`

```go
source, err := fileHeader.Open()
if err != nil {
	return err
}
defer source.Close()
```

`defer` откладывает вызов до выхода из функции независимо от того, какой `return` сработал. Это надёжный способ закрыть файл или завершить другой ресурс.

Несколько deferred-вызовов выполняются в обратном порядке. Аргументы отложенного вызова вычисляются в момент `defer`.

В транзакциях проекта используется:

```go
defer transaction.Rollback(context)
```

Если функция выйдет по ошибке до `Commit`, произойдёт rollback. После успешного `Commit` повторный `Rollback` просто завершится ожидаемой ошибкой «транзакция уже закрыта», которую здесь безопасно игнорировать.

## 11. `context.Context` и `*gin.Context` — разные вещи

В проекте оба параметра называются `context` в соответствии с соглашением репозитория, но типы совершенно разные.

### Стандартный `context.Context`

Он передаёт:

- отмену операции;
- deadline и timeout;
- значения, относящиеся к запросу.

Его принято передавать первым параметром и не хранить в структуре:

```go
func (store *Store) ByID(context context.Context, id int64) (*User, error)
```

HTTP-обработчик получает его из запроса:

```go
foundUser, err := server.users.ByID(context.Request.Context(), currentUserID(context))
```

Если клиент отключился или срок запроса истёк, pgx может прервать SQL-операцию через этот контекст.

Таймаут создаётся так:

```go
pingContext, cancel := context.WithTimeout(parentContext, 5*time.Second)
defer cancel()
```

`cancel` нужно вызывать, чтобы освободить ресурсы, даже если таймаут не наступил.

Не используйте `context.Background()` как универсальную замену request context в обработчике: тогда отмена клиентского запроса перестанет доходить до БД. Фоновые задачи, которые должны пережить запрос, создают отдельный продуманный контекст.

### `*gin.Context`

Это состояние конкретного HTTP-запроса в Gin:

```go
context.Param("id")
context.Query("notice")
context.PostForm("email")
context.GetHeader("Authorization")
context.JSON(http.StatusOK, result)
context.Set("userID", userID)
```

Он объединяет request/response, параметры маршрута, middleware и ответ. Это ближе к совокупности `request`, `response`, `params` и части `session` в Rails, чем к `context.Context`.

Gin Context предназначен для текущего запроса и не является общим объектом для произвольных goroutine.

## 12. Goroutine, каналы и конкурентность

Go запускает конкурентную функцию через `go`:

```go
go processTask(taskID)
```

Это goroutine — легковесная задача, планируемая runtime Go, а не обязательно отдельный поток ОС. `net/http` обслуживает каждый HTTP-запрос в своей goroutine, поэтому обработчики разных запросов уже выполняются конкурентно, даже если в коде нет ключевого слова `go`.

Канал передаёт значения между goroutine:

```go
results := make(chan Result)

go func() {
	results <- calculate()
}()

result := <-results
```

- `channel <- value` — отправить;
- `value := <-channel` — получить;
- `chan<- Result` — тип канала только для отправки;
- `<-chan Result` — тип канала только для получения;
- `close(channel)` закрывает канал; обычно это делает отправитель.

Для общего изменяемого состояния используют каналы или синхронизацию из `sync`: `Mutex`, `RWMutex`, `WaitGroup`, `Once`. В `internal/config` `sync.OnceFunc` гарантирует однократную загрузку `.env`.

Главные правила:

- не читать/изменять общую map или поля структуры конкурентно без защиты;
- не запускать goroutine «на всякий случай» для обычного последовательного SQL;
- учитывать отмену и завершение goroutine, чтобы не было утечек;
- проверять конкурентный код командой `go test -race ./...`, когда в проекте есть тесты.

В Go нет синтаксиса `async/await`: конкурентность выражается goroutine, каналами и синхронизацией.

## 13. Gin: сервер, зависимости и маршруты

### `Server` — контейнер зависимостей

В [`internal/httpapi/server.go`](../internal/httpapi/server.go):

```go
type Server struct {
	config *config.Config
	users  *user.Store
	tasks  *task.Store
	auth   *auth.Service
	logger *slog.Logger
	router *gin.Engine
}
```

Это ручной dependency injection: `NewServer` создаёт stores и services и сохраняет их в `Server`. Обработчики являются методами `*Server`, поэтому получают зависимости через `server.tasks`, `server.auth` и так далее.

Это не глобальный Service Locator: зависимости видны в сигнатуре конструктора и полях сервера.

### Маршруты

```go
router := gin.New()
router.GET("/health", handler)
router.POST("/register", server.registerSubmit)
```

`server.registerSubmit` — method value: функция с уже привязанным ресивером `server`.

Группа с middleware:

```go
api := router.Group("/api", server.jwtAuth())
{
	api.GET("/me", server.apiMe)
	api.GET("/tasks/:id", server.apiGetTask)
}
```

Получаются маршруты `/api/me` и `/api/tasks/:id`; перед обработчиком выполняется JWT middleware. Отдельные фигурные скобки здесь только ограничивают визуальный блок, специального смысла маршрутизации у них нет.

`:id` — параметр пути:

```go
id, err := strconv.ParseInt(context.Param("id"), 10, 64)
```

Аргументы `ParseInt`: строка, основание 10, размер результата 64 бита. HTTP-параметры всегда приходят строками, автоматического преобразования в `int64` здесь нет.

### Обработчик

Типичный обработчик:

```go
func (server *Server) apiMe(context *gin.Context) {
	currentUser, err := server.users.ByID(context.Request.Context(), currentUserID(context))
	if err != nil {
		context.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	context.JSON(http.StatusOK, currentUser)
}
```

После отправки ошибочного ответа нужен `return`, иначе функция продолжит выполнение и может попытаться записать второй ответ.

`http.StatusOK`, `http.StatusCreated`, `http.StatusNoContent` — именованные константы кодов 200, 201, 204 из `net/http`.

### JSON, формы и binding

Входная структура:

```go
type taskInput struct {
	Title    string  `json:"title" form:"title" binding:"required,min=3"`
	ImageURL *string `json:"image_url" form:"image_url"`
}
```

Использование:

```go
var input taskInput
if err := context.ShouldBindJSON(&input); err != nil {
	context.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	return
}
```

Почему `&input`: decoder должен изменить локальную структуру, поэтому получает её адрес.

- `ShouldBindJSON` читает JSON и возвращает ошибку, не отправляя ответ сам.
- `ShouldBind` выбирает binding по HTTP-методу и Content-Type, подходит здесь и для JSON, и для форм.
- Варианты `Bind...` могут сами прервать запрос с ошибкой; в проекте ответ формируется явно через `ShouldBind...`.
- `binding:"required"` проверяет присутствие ненулевого значения.
- Тег `form` связывает поле с данными формы, `json` — с JSON.

Для простых HTML-форм проект также читает поля напрямую: `context.PostForm("email")`, `context.PostFormArray("tag_ids")`, `context.Query("notice")`.

### Middleware, `Next` и `Abort`

```go
func (server *Server) jwtAuth() gin.HandlerFunc {
	return func(context *gin.Context) {
		claims, err := server.auth.ParseAccess(bearerToken)
		if err != nil {
			context.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		context.Set("userID", claims.UserID)
		context.Next()
	}
}
```

Внешняя функция создаёт middleware и захватывает `server`; внутренняя выполняется на запрос.

- `context.Set`/`Get` передают request-scoped данные между middleware и обработчиком. `Get` возвращает `any`, поэтому нужен type assertion или типизированный helper.
- `context.Next()` выполняет оставшуюся цепочку и позволяет написать код до и после неё.
- `Abort...` останавливает цепочку. Простой `return` выходит лишь из текущей функции, поэтому для запрета доступа используют именно `Abort` плюс `return`.

В проекте два способа аутентификации:

- браузерные страницы — cookie-сессии и `sessionAuth`;
- REST API — Bearer JWT и `jwtAuth`.

Cookie-сессия здесь подписана, но не зашифрована: в неё не следует класть секреты.

### HTML-шаблоны

```go
router.LoadHTMLGlob("web/templates/*")
context.HTML(http.StatusOK, "tasks.html", gin.H{
	"title": "Задачи",
	"tasks": tasks,
})
```

Gin использует `html/template`. Данные передаются явно; `gin.H` — map с любыми значениями. Стандартный `html/template` экранирует вывод по контексту, что защищает от XSS лучше, чем ручная конкатенация HTML.

Пути `web/templates/*` и `web/static` относительные: при запуске бинарника рабочая директория должна содержать эти ресурсы. Один собранный `.go`-бинарник не включает их автоматически.

## 14. Доступ к Postgres: pgx, sqlc и Store

### Пул соединений

`*pgxpool.Pool` — пул соединений с Postgres, а не одно соединение. Его создают один раз в `main`, передают в stores и закрывают при завершении программы.

Все SQL-операции получают `context.Context`.

### sqlc вместо Active Record

Цепочка генерации:

1. Схема находится в `internal/db/migrations/*.sql`.
2. Запросы написаны в `internal/db/queries/*.sql`.
3. `sqlc.yaml` задаёт PostgreSQL, pgx и выходной пакет `internal/db/dbgen`.
4. `make generate` запускает `go tool sqlc generate`.
5. sqlc создаёт Go-структуры и типизированные методы.

Запрос:

```sql
-- name: GetUserByID :one
SELECT id, email, password_hash, created_at
FROM users
WHERE id = $1;
```

Аннотация `-- name: GetUserByID :one` просит sqlc создать метод `GetUserByID`, возвращающий одну строку. Другие стандартные аннотации sqlc включают `:many` для списка, `:exec` для выполнения без результата и `:execrows` для числа затронутых строк.

Сгенерированные файлы содержат `Code generated ... DO NOT EDIT`. Их не редактируют: меняют SQL или миграции и запускают генерацию заново. В проекте `make generate` также пересобирает CSS.

В сгенерированном `Scan` встречаются адреса полей:

```go
err := row.Scan(&user.ID, &user.Email)
```

Драйвер должен записать значения в существующие поля, поэтому передаёт указатели, а не копии значений.

### Зачем нужны доменные `Store`

`internal/user`, `internal/task`, `internal/agent` и `internal/queue` — тонкие обёртки над `dbgen.Queries`:

- скрывают детали pgx от HTTP-слоя;
- превращают `pgx.ErrNoRows` в `ErrNotFound`;
- превращают код Postgres `23505` в `ErrEmailTaken` или `ErrNameTaken`;
- собирают несколько запросов в транзакцию.

Это не Active Record:

- у `Task` нет методов `save`, `destroy` и callbacks;
- связи не подгружаются лениво;
- изменение поля структуры само не отправляет SQL;
- запросы и транзакции видны явно;
- сгенерированная структура — данные, а `Store` выполняет операции.

### Транзакции

Упрощённый фрагмент из `internal/task/task.go`:

```go
transaction, err := store.pool.Begin(context)
if err != nil {
	return nil, err
}
defer transaction.Rollback(context)

createdTask, err := store.queries.WithTx(transaction).CreateTask(context, params)
if err != nil {
	return nil, err
}
if err := syncRouting(context, store.queries.WithTx(transaction), createdTask); err != nil {
	return nil, err
}
if err := transaction.Commit(context); err != nil {
	return nil, err
}
```

`WithTx(transaction)` возвращает объект запросов, привязанный именно к этой транзакции. Если часть запросов выполнить через обычный `store.queries`, они могут пойти вне транзакции — атомарность исчезнет.

`syncRouting` тоже получает transactional `*dbgen.Queries`, поэтому удаление и создание связей происходят в той же транзакции.

### Миграции goose

В SQL-файлах есть секции:

```sql
-- +goose Up
CREATE TABLE users (/* ... */);

-- +goose Down
DROP TABLE users;
```

`Up` накатывает версию, `Down` описывает откат. goose хранит применённые версии в `goose_db_version`. В отличие от Rails, структура миграции здесь — обычный SQL, а не DSL Ruby.

## 15. Модули, зависимости и команды Go

### `go.mod` и `go.sum`

`go.mod` содержит:

- имя модуля: `module golang`;
- версию языка/минимальную версию toolchain в директиве `go`;
- прямые и косвенные зависимости;
- директиву `tool` для sqlc.

Поэтому внутренний импорт выглядит как `golang/internal/task`: `golang` — корень модуля, не URL репозитория в данном проекте.

`go.sum` фиксирует криптографические контрольные суммы содержимого зависимостей. Оба файла коммитятся.

`// indirect` означает, что зависимость нужна транзитивно, а не импортируется непосредственно кодом проекта.

### Основные команды

```bash
go run ./cmd/server       # скомпилировать и запустить пакет server
go build -o bin/golang ./cmd/server # собрать исполняемый файл
gofmt -w internal         # стандартно отформатировать Go-код
go vet ./...              # статические проверки всех пакетов
go test ./...             # тесты всех пакетов
go test -race ./...       # тесты с детектором гонок
go mod tidy               # привести зависимости go.mod/go.sum к импортам
```

`./...` означает все пакеты от текущей директории рекурсивно. `go run ./cmd/server` запускает пакет целиком, а не только файл `main.go`.

Go форматирует код единообразно через `gofmt`; споров о пробелах и расположении скобок, как с разными Ruby-стилями, быть не должно.

В production обычно выполняют `go build` и запускают бинарник, а не используют `go run`. Для этого проекта рядом также нужны шаблоны и статические файлы, если их специально не встроить в бинарник.

## 16. Что такое Makefile

`Makefile` — файл задач для утилиты `make`. В этом проекте он играет роль коротких команд, похожих на `rake db:migrate` или `rails db:setup`.

Простейшая задача:

```make
run:
	go run ./cmd/server
```

- `run` — target, цель;
- строка с отступом — рецепт, команда оболочки;
- перед командой должен быть **символ табуляции**, а не произвольные пробелы;
- `make run` выполняет рецепт цели `run`.

`make` изначально следит за файлами и временем их изменения. Если файл с именем `run` существует, make может решить, что цель уже выполнена. Поэтому команды объявляют phony:

```make
.PHONY: run build generate css db-setup
```

Такие цели всегда выполняются как команды, даже если существует одноимённый файл.

### Переменные Makefile

```make
TAILWINDCSS_VERSION := 4.3.5
TAILWINDCSS := bin/tailwindcss
TAILWINDCSS_URL := https://example.test/$(TAILWINDCSS_VERSION)
```

Синтаксис `:=` здесь относится к **make**, не к Go. Он вычисляет правую часть при чтении Makefile. Значение подставляется через `$(ИМЯ)`.

```make
TAILWINDCSS_OS := $(shell uname -s | tr '[:upper:]' '[:lower:]')
```

`$(shell ...)` выполняет команду оболочки и подставляет её stdout.

В рецепте `$@` — автоматическая переменная make с именем текущей цели:

```make
$(TAILWINDCSS):
	curl -fsSL "$(TAILWINDCSS_URL)" -o "$@.download"
```

Если цель — `bin/tailwindcss`, `$@` раскроется в этот путь.

### Зависимости целей

```make
css: $(TAILWINDCSS)
	$(TAILWINDCSS) -i ./web/static/input.css -o ./web/static/style.css --minify
```

Перед `css` make проверит цель `bin/tailwindcss` и при необходимости скачает CLI. Затем выполнит сборку CSS.

`$(MAKE)` — рекурсивный вызов того же make:

```make
generate:
	go tool sqlc generate
	$(MAKE) css
```

То есть `make generate` сначала генерирует код sqlc, затем выполняет цель `css`.

### Команды этого проекта

| Команда | Что делает | Аналог из Rails |
|---|---|---|
| `make run` | `go run ./cmd/server` | `rails server` |
| `make build` | собирает `bin/golang` | подготовка исполняемого артефакта |
| `make generate` | генерирует sqlc-код и CSS | отдельные генераторы/assets |
| `make css` | однократно собирает Tailwind CSS | сборка CSS |
| `make css-watch` | следит за CSS и шаблонами | watcher assets |
| `make db-create` | создаёт БД | `rails db:create` |
| `make db-migrate` | применяет миграции | `rails db:migrate` |
| `make db-seed` | заполняет начальные данные | `rails db:seed` |
| `make db-setup` | create + migrate + seed | `rails db:setup` |
| `make db-drop` | удаляет БД | `rails db:drop` |
| `make db-reset` | пересоздаёт и заполняет БД | `rails db:reset` |

В отличие от Rake, make не является частью Go: это отдельная системная утилита. Здесь она выбрана как удобный единый интерфейс к Go, sqlc и Tailwind.

## 17. Как устроен этот проект

```text
cmd/
  server/          исполняемый HTTP-сервер
  db/              CLI для БД
internal/
  config/          загрузка конфигурации
  db/
    migrations/    goose SQL-миграции
    queries/       исходные SQL-запросы sqlc
    dbgen/         сгенерированный Go-код, не редактировать
    db.go          пул pgx и подключение
  httpapi/         Server, маршруты, middleware, handlers, uploads
  auth/            JWT, refresh-токены, bcrypt
  user/            операции с пользователями
  agent/           операции с агентами
  task/            задачи и их транзакции
  queue/           очереди, теги и маршрутизация
  logging/         настройка slog
web/
  templates/       HTML-шаблоны
  static/          CSS и статические файлы
Makefile           команды разработки
go.mod/go.sum      модуль и зависимости
sqlc.yaml          настройки генерации
```

Путь запроса API можно читать так:

```text
main
  → NewServer
  → setupRouter
  → jwtAuth / другой middleware
  → метод Server, например apiGetTask
  → task.Store
  → dbgen.Queries
  → pgxpool
  → Postgres
  → JSON через gin.Context
```

Для браузерных страниц вместо JWT обычно участвует session middleware, а ответ формируется через `context.HTML`.

## 18. Частые ловушки после Ruby/Rails

1. **Неиспользуемая переменная или импорт не компилируются.** Это осознанное ограничение Go.
2. **Ошибку нужно вернуть или обработать.** Она не всплывёт сама, как исключение.
3. **`return nil` подходит не для любого типа.** Для `string` возвращают `""`, для `int` — `0`, для среза/map/указателя можно `nil`.
4. **Пустая строка, `0` и пустой срез не являются `false`.** Условие `if value` допустимо только для `bool`.
5. **Равенство имеет строгие типы.** Нельзя сравнивать `int` с `int64` без преобразования. Срезы, map и функции нельзя сравнивать через `==` между собой, кроме сравнения с `nil`.
6. **Структура не сохраняется в БД сама.** Нужен явный метод `Store`.
7. **Поле со строчной буквы невидимо другим пакетам и обычно не сериализуется encoding/json.** Поля JSON-моделей экспортируют с заглавной буквы.
8. **Тег `json` не валидирует вход.** Валидацию задают отдельно, например `binding`.
9. **Всё передаётся по значению.** Но указатель, срез или map внутри скопированного значения могут ссылаться на общие данные.
10. **`append` нужно присваивать.** `items = append(items, item)`.
11. **Map и срезы не являются безопасными для любых конкурентных операций.** Даже независимые HTTP-запросы выполняются параллельно.
12. **Нет перегрузки методов, значений параметров по умолчанию и именованных аргументов.** Вместо длинного набора опций используют params-struct или functional options.
13. **Нет наследования классов.** Используют композицию, встраивание и небольшие интерфейсы.
14. **Нет Rails callbacks и concern.** Последовательность операций пишут явно.
15. **Запуск зависит от рабочей директории.** `LoadHTMLGlob("web/templates/*")` ищет файлы относительно неё.
16. **Сгенерированный код не правят.** Для `dbgen` источником истины являются SQL и `sqlc.yaml`.
17. **Не вся ошибка равна 500.** `ErrNotFound`, `ErrEmailTaken` и нарушения binding переводятся в подходящие HTTP-статусы.
18. **Не вся `nil`-подобная ситуация одинакова.** `nil`, пустая строка, пустой срез, нулевой `time.Time` и SQL `NULL` — разные состояния.

## 19. Минимальный словарь синтаксиса

| Запись | Значение |
|---|---|
| `value := expression` | объявить переменную с выведенным типом |
| `value = expression` | присвоить существующей переменной |
| `*Type` | тип «указатель на Type» |
| `&value` | адрес значения |
| `*pointer` | значение по адресу, разыменование |
| `[]Type` | срез элементов Type |
| `[N]Type` | массив из N элементов |
| `map[Key]Value` | map с заданными типами ключа и значения |
| `func(...) (...)` | тип или литерал функции |
| `values...` | раскрыть срез в variadic-аргументы |
| `parameter ...Type` | принять переменное число аргументов |
| `value, ok := ...` | результат plus признак успеха: map, type assertion и другие операции |
| `_` | отбросить значение или выполнить blank import |
| `<-channel` | получить из канала |
| `channel <- value` | отправить в канал |
| `go function()` | запустить функцию в goroutine |
| `defer function()` | выполнить при выходе из текущей функции |
| `Type(value)` | явное преобразование, если оно допустимо |
| `value.(Type)` | type assertion для интерфейсного значения |
| `%w` | обернуть ошибку с сохранением цепочки |
| `0o755` | восьмеричные права файла; префикс `0o` |
| `1 << 20` | побитовый сдвиг влево, здесь 2^20 |

## 20. Что читать в коде дальше

Хороший порядок по реальным файлам:

1. [`cmd/server/main.go`](../cmd/server/main.go) — сборка приложения и время жизни пула.
2. [`internal/httpapi/server.go`](../internal/httpapi/server.go) — зависимости, middleware и маршруты.
3. [`internal/httpapi/auth_handlers.go`](../internal/httpapi/auth_handlers.go) — binding, ошибки, JSON, HTML и сессии.
4. [`internal/httpapi/middleware.go`](../internal/httpapi/middleware.go) — `Next`, `Abort`, type assertion и контексты.
5. [`internal/user/user.go`](../internal/user/user.go) — указатели, методы, алиасы и доменные ошибки.
6. [`internal/task/task.go`](../internal/task/task.go) — срезы, транзакции и `defer`.
7. [`internal/queue/store.go`](../internal/queue/store.go) — map, grouping, `range`, `switch` и составные структуры.
8. [`internal/db/dbgen/models.go`](../internal/db/dbgen/models.go) — сгенерированные модели, nullable-указатели и теги.
9. [`internal/auth/auth.go`](../internal/auth/auth.go) — встраивание, closures, `any`, named return values и ротация токенов.
10. [`Makefile`](../Makefile) и [`sqlc.yaml`](../sqlc.yaml) — автоматизация и генерация кода.

После этих файлов основной синтаксис остального приложения уже не должен выглядеть незнакомо.
