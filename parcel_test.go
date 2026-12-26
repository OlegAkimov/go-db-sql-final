package main

import (
	"database/sql"
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var (
	// randSource источник псевдо случайных чисел.
	// Для повышения уникальности в качестве seed
	// используется текущее время в unix формате (в виде числа)
	randSource = rand.NewSource(time.Now().UnixNano())
	// randRange использует randSource для генерации случайных чисел
	randRange = rand.New(randSource)
)

// testSchema — схема таблицы parcel, совпадающая со схемой в tracker.db.
// Создаётся в тестовой БД, чтобы тесты были изолированными.
const testSchema = `
CREATE TABLE parcel (
	number     INTEGER PRIMARY KEY AUTOINCREMENT,
	client     INTEGER     NOT NULL,
	status     VARCHAR(128) NOT NULL,
	address    VARCHAR(512) NOT NULL,
	created_at TEXT        NOT NULL
);`

// openTestDB настраивает подключение к изолированной тестовой БД в памяти.
// Тесты интеграционные, поэтому для каждого теста создаётся своя чистая БД:
// тесты не зависят друг от друга и не засоряют tracker.db.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)

	// для БД в памяти важно использовать одно соединение:
	// каждое новое соединение к :memory: получает новую пустую БД,
	// поэтому ограничиваем пул одним соединением
	db.SetMaxOpenConns(1)

	_, err = db.Exec(testSchema)
	require.NoError(t, err)

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

// getTestParcel возвращает тестовую посылку
func getTestParcel() Parcel {
	return Parcel{
		Client:    1000,
		Status:    ParcelStatusRegistered,
		Address:   "test",
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

// TestAddGetDelete проверяет добавление, получение и удаление посылки
func TestAddGetDelete(t *testing.T) {
	// prepare
	db := openTestDB(t)
	store := NewParcelStore(db)
	parcel := getTestParcel()

	// add
	// добавляем новую посылку в БД, убедимся в отсутствии ошибки и наличии идентификатора
	id, err := store.Add(parcel)
	require.NoError(t, err)
	require.NotZero(t, id)

	// идентификатор посылки равен её номеру в таблице
	parcel.Number = id

	// get
	// получаем только что добавленную посылку, убедимся в отсутствии ошибки
	got, err := store.Get(id)
	require.NoError(t, err)

	// проверим, что значения всех полей в полученном объекте совпадают
	// со значениями полей в переменной parcel
	require.Equal(t, parcel, got)

	// delete
	// удаляем добавленную посылку, убедимся в отсутствии ошибки
	err = store.Delete(id)
	require.NoError(t, err)

	// проверим, что посылку больше нельзя получить из БД
	_, err = store.Get(id)
	require.Error(t, err)
}

// TestSetAddress проверяет обновление адреса
func TestSetAddress(t *testing.T) {
	// prepare
	db := openTestDB(t)
	store := NewParcelStore(db)
	parcel := getTestParcel()

	// add
	// добавляем новую посылку в БД, убедимся в отсутствии ошибки и наличии идентификатора
	id, err := store.Add(parcel)
	require.NoError(t, err)
	require.NotZero(t, id)

	// set address
	// обновляем адрес, убедимся в отсутствии ошибки
	newAddress := "new test address"
	err = store.SetAddress(id, newAddress)
	require.NoError(t, err)

	// check
	// получаем добавленную посылку и убедимся, что адрес обновился
	got, err := store.Get(id)
	require.NoError(t, err)
	require.Equal(t, newAddress, got.Address)
}

// TestSetStatus проверяет обновление статуса
func TestSetStatus(t *testing.T) {
	// prepare
	db := openTestDB(t)
	store := NewParcelStore(db)
	parcel := getTestParcel()

	// add
	// добавляем новую посылку в БД, убедимся в отсутствии ошибки и наличии идентификатора
	id, err := store.Add(parcel)
	require.NoError(t, err)
	require.NotZero(t, id)

	// set status
	// обновляем статус, убедимся в отсутствии ошибки
	newStatus := ParcelStatusSent
	err = store.SetStatus(id, newStatus)
	require.NoError(t, err)

	// check
	// получаем добавленную посылку и убедимся, что статус обновился
	got, err := store.Get(id)
	require.NoError(t, err)
	require.Equal(t, newStatus, got.Status)
}

// TestGetByClient проверяет получение посылок по идентификатору клиента
func TestGetByClient(t *testing.T) {
	// prepare
	db := openTestDB(t)
	store := NewParcelStore(db)

	parcels := []Parcel{
		getTestParcel(),
		getTestParcel(),
		getTestParcel(),
	}
	parcelMap := map[int]Parcel{}

	// задаём всем посылкам один и тот же идентификатор клиента
	client := randRange.Intn(10_000_000)
	parcels[0].Client = client
	parcels[1].Client = client
	parcels[2].Client = client

	// add
	for i := 0; i < len(parcels); i++ {
		// добавляем новую посылку в БД, убедимся в отсутствии ошибки и наличии идентификатора
		id, err := store.Add(parcels[i])
		require.NoError(t, err)
		require.NotZero(t, id)

		// обновляем идентификатор добавленной у посылки
		parcels[i].Number = id

		// сохраняем добавленную посылку в структуру map, чтобы её можно было легко достать по идентификатору посылки
		parcelMap[id] = parcels[i]
	}

	// get by client
	// получаем список посылок по идентификатору клиента, сохранённого в переменной client
	storedParcels, err := store.GetByClient(client)
	// убедимся в отсутствии ошибки
	require.NoError(t, err)
	// убедимся, что количество полученных посылок совпадает с количеством добавленных
	require.Len(t, storedParcels, len(parcels))

	// check
	for _, parcel := range storedParcels {
		// в parcelMap лежат добавленные посылки, ключ - идентификатор посылки, значение - сама посылка
		// убедимся, что все посылки из storedParcels есть в parcelMap
		saved, ok := parcelMap[parcel.Number]
		require.Truef(t, ok, "посылка № %d отсутствует в parcelMap", parcel.Number)

		// убедимся, что значения полей полученных посылок заполнены верно
		require.Equal(t, saved, parcel)
	}
}