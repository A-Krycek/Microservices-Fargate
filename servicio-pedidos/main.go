package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"log"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Orden struct {
	ID       int64  `json:"id" dynamodbav:"id"`
	Cliente  string `json:"cliente" dynamodbav:"cliente"`
	Producto string `json:"producto" dynamodbav:"producto"`
	Cantidad int    `json:"cantidad" dynamodbav:"cantidad"`
	Estado   string `json:"estado" dynamodbav:"estado"`
	Fecha    string `json:"fecha" dynamodbav:"fecha"`
}

func escribirJson(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

func main() {
	cloud := os.Getenv("DB_TYPE") == "dynamodb"
	var d *dynamodb.Client
	table := aws.String(os.Getenv("DYNAMODB_TABLE"))
	ctx := context.Background()
	key := func(id string) map[string]types.AttributeValue {
		return map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}}
	}
	var db *sql.DB
	var err error
	if cloud {
		cfg, e := config.LoadDefaultConfig(ctx)
		if e != nil {
			log.Fatal(e)
		}
		d = dynamodb.NewFromConfig(cfg)
	} else {
		archivoDb := os.Getenv("SQLITE_FILE")
		if archivoDb == "" {
			archivoDb = "/datos/orders.db"
		}
		os.MkdirAll(filepath.Dir(archivoDb), 0755)

		db, err = sql.Open("sqlite", archivoDb)
		if err != nil {
			log.Fatal(err)
		}
		defer db.Close()

		_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS ordenes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			cliente TEXT NOT NULL,
			producto TEXT NOT NULL,
			cantidad INTEGER NOT NULL,
			estado TEXT NOT NULL,
			fecha TEXT NOT NULL
		)
	`)
		if err != nil {
			log.Fatal(err)
		}

	}
	router := http.NewServeMux()

	router.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		escribirJson(w, 200, map[string]any{"activo": true, "modulo": "orders", "puerto": 8002})
	})

	crearOrden := func(w http.ResponseWriter, r *http.Request) {
		var o Orden
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			escribirJson(w, 400, map[string]string{"mensaje": "Formato JSON incorrecto"})
			return
		}
		if strings.TrimSpace(o.Cliente) == "" || strings.TrimSpace(o.Producto) == "" || o.Cantidad <= 0 {
			escribirJson(w, 400, map[string]string{"mensaje": "Indique cliente, producto y cantidad mayor a 0"})
			return
		}
		if o.Estado == "" {
			o.Estado = "registrado"
		}
		o.Fecha = time.Now().Format("2006-01-02 15:04:05")

		if cloud {
			n, e := rand.Int(rand.Reader, big.NewInt(1<<52))
			if e != nil {
				escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
				return
			}
			o.ID = n.Int64() + 1
			item, e := attributevalue.MarshalMap(o)
			if e == nil {
				item["id"] = &types.AttributeValueMemberS{Value: strconv.FormatInt(o.ID, 10)}
				_, e = d.PutItem(ctx, &dynamodb.PutItemInput{TableName: table, Item: item, ConditionExpression: aws.String("attribute_not_exists(id)")})
			}
			if e != nil {
				escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
				return
			}
			escribirJson(w, 201, o)
			return
		}
		res, err := db.Exec(
			"INSERT INTO ordenes (cliente, producto, cantidad, estado, fecha) VALUES (?, ?, ?, ?, ?)",
			o.Cliente, o.Producto, o.Cantidad, o.Estado, o.Fecha,
		)
		if err != nil {
			escribirJson(w, 500, map[string]string{"mensaje": err.Error()})
			return
		}
		o.ID, _ = res.LastInsertId()
		escribirJson(w, 201, o)
	}
	router.HandleFunc("POST /orders", crearOrden)
	router.HandleFunc("POST /pedidos", crearOrden)

	listarOrdenes := func(w http.ResponseWriter, r *http.Request) {
		if cloud {
			result := []Orden{}
			pages := dynamodb.NewScanPaginator(d, &dynamodb.ScanInput{TableName: table, ConsistentRead: aws.Bool(true)})
			for pages.HasMorePages() {
				p, e := pages.NextPage(ctx)
				if e != nil {
					escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
					return
				}
				for _, item := range p.Items {
					var o Orden
					item["id"] = &types.AttributeValueMemberN{Value: item["id"].(*types.AttributeValueMemberS).Value}
					if e = attributevalue.UnmarshalMap(item, &o); e != nil {
						escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
						return
					}
					result = append(result, o)
				}
			}
			escribirJson(w, 200, result)
			return
		}
		rows, err := db.Query("SELECT id, cliente, producto, cantidad, estado, fecha FROM ordenes ORDER BY id ASC")
		if err != nil {
			escribirJson(w, 500, map[string]string{"mensaje": err.Error()})
			return
		}
		defer rows.Close()

		resultado := []Orden{}
		for rows.Next() {
			var o Orden
			if err := rows.Scan(&o.ID, &o.Cliente, &o.Producto, &o.Cantidad, &o.Estado, &o.Fecha); err == nil {
				resultado = append(resultado, o)
			}
		}
		escribirJson(w, 200, resultado)
	}
	router.HandleFunc("GET /orders", listarOrdenes)
	router.HandleFunc("GET /pedidos", listarOrdenes)

	obtenerOrden := func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var o Orden
		if cloud {
			p, e := d.GetItem(ctx, &dynamodb.GetItemInput{TableName: table, Key: key(id), ConsistentRead: aws.Bool(true)})
			if e != nil {
				escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
				return
			}
			if len(p.Item) == 0 {
				escribirJson(w, 404, map[string]string{"mensaje": "Orden no encontrada"})
				return
			}
			p.Item["id"] = &types.AttributeValueMemberN{Value: id}
			if e = attributevalue.UnmarshalMap(p.Item, &o); e != nil {
				escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
				return
			}
			escribirJson(w, 200, o)
			return
		}
		err := db.QueryRow("SELECT id, cliente, producto, cantidad, estado, fecha FROM ordenes WHERE id = ?", id).
			Scan(&o.ID, &o.Cliente, &o.Producto, &o.Cantidad, &o.Estado, &o.Fecha)
		if err != nil {
			escribirJson(w, 404, map[string]string{"mensaje": "Orden no encontrada"})
			return
		}
		escribirJson(w, 200, o)
	}
	router.HandleFunc("GET /orders/{id}", obtenerOrden)
	router.HandleFunc("GET /pedidos/{id}", obtenerOrden)

	actualizarOrden := func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var datos struct {
			Estado string `json:"estado" dynamodbav:"estado"`
		}
		if err := json.NewDecoder(r.Body).Decode(&datos); err != nil || strings.TrimSpace(datos.Estado) == "" {
			escribirJson(w, 400, map[string]string{"mensaje": "Envie el nuevo estado (ej: despachado, cancelado)"})
			return
		}
		if cloud {
			_, e := d.UpdateItem(ctx, &dynamodb.UpdateItemInput{TableName: table, Key: key(id), ConditionExpression: aws.String("attribute_exists(id)"), UpdateExpression: aws.String("SET #s = :s"), ExpressionAttributeNames: map[string]string{"#s": "estado"}, ExpressionAttributeValues: map[string]types.AttributeValue{":s": &types.AttributeValueMemberS{Value: datos.Estado}}})
			if e != nil {
				var ce *types.ConditionalCheckFailedException
				if errors.As(e, &ce) {
					escribirJson(w, 404, map[string]string{"mensaje": "Orden no encontrada"})
				} else {
					escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
				}
				return
			}
			escribirJson(w, 200, map[string]string{"id": id, "estado": datos.Estado})
			return
		}
		res, err := db.Exec("UPDATE ordenes SET estado = ? WHERE id = ?", datos.Estado, id)
		if err != nil {
			escribirJson(w, 500, map[string]string{"mensaje": err.Error()})
			return
		}
		afectadas, _ := res.RowsAffected()
		if afectadas == 0 {
			escribirJson(w, 404, map[string]string{"mensaje": "Orden no encontrada"})
			return
		}
		escribirJson(w, 200, map[string]string{"id": id, "estado": datos.Estado})
	}
	router.HandleFunc("PUT /orders/{id}", actualizarOrden)
	router.HandleFunc("PUT /pedidos/{id}", actualizarOrden)

	eliminarOrden := func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if cloud {
			p, e := d.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: table, Key: key(id), ReturnValues: types.ReturnValueAllOld})
			if e != nil {
				escribirJson(w, 500, map[string]string{"mensaje": e.Error()})
				return
			}
			if len(p.Attributes) == 0 {
				escribirJson(w, 404, map[string]string{"mensaje": "Orden no encontrada"})
				return
			}
			escribirJson(w, 200, map[string]string{"mensaje": "Orden eliminada exitosamente"})
			return
		}
		res, err := db.Exec("DELETE FROM ordenes WHERE id = ?", id)
		if err != nil {
			escribirJson(w, 500, map[string]string{"mensaje": err.Error()})
			return
		}
		afectadas, _ := res.RowsAffected()
		if afectadas == 0 {
			escribirJson(w, 404, map[string]string{"mensaje": "Orden no encontrada"})
			return
		}
		escribirJson(w, 200, map[string]string{"mensaje": "Orden eliminada exitosamente"})
	}
	router.HandleFunc("DELETE /orders/{id}", eliminarOrden)
	router.HandleFunc("DELETE /pedidos/{id}", eliminarOrden)

	log.Println("Orders API escuchando en puerto 8002")
	log.Fatal(http.ListenAndServe(":8002", router))
}
