import os
import sqlite3
from flask import Flask, request, jsonify

app = Flask(__name__)
ARCHIVO_DB = os.environ.get("SQLITE_FILE", "/datos/users.db")
CLOUD = os.getenv("DB_TYPE", "sqlite") == "dynamodb"
if CLOUD:
    import boto3
    import secrets
    from botocore.exceptions import ClientError
    tabla = boto3.resource("dynamodb", region_name=os.getenv("AWS_REGION", "us-east-1")).Table(os.environ["DYNAMODB_TABLE"])
else:
    os.makedirs(os.path.dirname(ARCHIVO_DB), exist_ok=True)

def publico(item):
    return {"id": int(item["id"]), "nombre": item["nombre"], "correo": item["correo"]}

def guardar(item, condition):
    try:
        tabla.put_item(Item=item, ConditionExpression=condition)
        return True
    except ClientError as e:
        if e.response["Error"]["Code"] == "ConditionalCheckFailedException":
            return False
        raise


def abrir_conexion():
    cx = sqlite3.connect(ARCHIVO_DB)
    cx.row_factory = sqlite3.Row
    return cx

def init_db():
    with abrir_conexion() as cx:
        cx.execute("""
            CREATE TABLE IF NOT EXISTS usuarios (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                nombre TEXT NOT NULL,
                correo TEXT NOT NULL,
                credencial TEXT NOT NULL
            )
        """)

if not CLOUD: init_db()

@app.get("/status")
def status():
    return jsonify({"activo": True, "modulo": "users", "puerto": 8000})

@app.route("/users", methods=["POST"])
@app.route("/usuarios", methods=["POST"])
def registrar_usuario():
    datos = request.get_json(silent=True) or {}
    nombre = datos.get("nombre") or datos.get("name")
    correo = datos.get("correo") or datos.get("email")
    credencial = datos.get("credencial") or datos.get("password")
    if not nombre or not correo or not credencial:
        return jsonify({"mensaje": "Faltan campos: nombre, correo y credencial"}), 400

    if CLOUD:
        while True:
            item = dict(id=str(secrets.randbelow(2**52)+1), nombre=nombre, correo=correo, credencial=credencial)
            if guardar(item, "attribute_not_exists(id)"): return jsonify(publico(item)), 201
    with abrir_conexion() as cx:
        cursor = cx.execute(
            "INSERT INTO usuarios (nombre, correo, credencial) VALUES (?, ?, ?)",
            (nombre, correo, credencial)
        )
        cx.commit()
        nuevo_id = cursor.lastrowid
    return jsonify({"id": nuevo_id, "nombre": nombre, "correo": correo}), 201

@app.route("/users", methods=["GET"])
@app.route("/usuarios", methods=["GET"])
def obtener_todos():
    if CLOUD:
        items, args = [], {"ConsistentRead": True}
        while True:
            page = tabla.scan(**args)
            items.extend(publico(x) for x in page["Items"])
            if "LastEvaluatedKey" not in page: break
            args["ExclusiveStartKey"] = page["LastEvaluatedKey"]
        return jsonify(sorted(items, key=lambda x:x["id"]))
    with abrir_conexion() as cx:
        filas = cx.execute("SELECT id, nombre, correo FROM usuarios").fetchall()
        return jsonify([dict(fila) for fila in filas])

@app.route("/users/<int:user_id>", methods=["GET"])
@app.route("/usuarios/<int:user_id>", methods=["GET"])
def obtener_por_id(user_id):
    if CLOUD:
        item = tabla.get_item(Key={"id":str(user_id)}, ConsistentRead=True).get("Item")
        return jsonify(publico(item)) if item else (jsonify({"mensaje":"No existe ese usuario"}),404)
    with abrir_conexion() as cx:
        fila = cx.execute("SELECT id, nombre, correo FROM usuarios WHERE id = ?", (user_id,)).fetchone()
        if fila is None:
            return jsonify({"mensaje": "No existe ese usuario"}), 404
        return jsonify(dict(fila))

@app.route("/users/<int:user_id>", methods=["PUT"])
@app.route("/usuarios/<int:user_id>", methods=["PUT"])
def modificar_usuario(user_id):
    datos = request.get_json(silent=True) or {}
    nombre = datos.get("nombre") or datos.get("name")
    correo = datos.get("correo") or datos.get("email")
    credencial = datos.get("credencial") or datos.get("password")
    if not nombre or not correo or not credencial:
        return jsonify({"mensaje": "Faltan campos para actualizar"}), 400

    if CLOUD:
        item = dict(id=str(user_id), nombre=nombre, correo=correo, credencial=credencial)
        if not guardar(item, "attribute_exists(id)"): return jsonify({"mensaje":"No existe ese usuario"}),404
        return jsonify(publico(item))
    with abrir_conexion() as cx:
        cursor = cx.execute(
            "UPDATE usuarios SET nombre = ?, correo = ?, credencial = ? WHERE id = ?",
            (nombre, correo, credencial, user_id)
        )
        cx.commit()
        if cursor.rowcount == 0:
            return jsonify({"mensaje": "No existe ese usuario"}), 404
    return jsonify({"id": user_id, "nombre": nombre, "correo": correo})

@app.route("/users/<int:user_id>", methods=["DELETE"])
@app.route("/usuarios/<int:user_id>", methods=["DELETE"])
def borrar_usuario(user_id):
    if CLOUD:
        old = tabla.delete_item(Key={"id":str(user_id)}, ReturnValues="ALL_OLD")
        if not old.get("Attributes"): return jsonify({"mensaje":"No existe ese usuario"}),404
        return jsonify({"mensaje":"Registro borrado correctamente"})
    with abrir_conexion() as cx:
        cursor = cx.execute("DELETE FROM usuarios WHERE id = ?", (user_id,))
        cx.commit()
        if cursor.rowcount == 0:
            return jsonify({"mensaje": "No existe ese usuario"}), 404
    return jsonify({"mensaje": "Registro borrado correctamente"})

if __name__ == "__main__":
    app.run(host="0.0.0.0", port=8000)
