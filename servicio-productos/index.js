const fastify = require('fastify')({ logger: true });
const { DatabaseSync } = require('node:sqlite');
const fs = require('node:fs');
const path = require('node:path');

const archivoDb = process.env.SQLITE_FILE || '/datos/products.db';
const cloud = process.env.DB_TYPE === 'dynamodb';
const { DynamoDBClient } = require('@aws-sdk/client-dynamodb');
const { DynamoDBDocumentClient, PutCommand, GetCommand, ScanCommand, DeleteCommand } = require('@aws-sdk/lib-dynamodb');
const { randomInt } = require('node:crypto');
const client = cloud ? DynamoDBDocumentClient.from(new DynamoDBClient({region:process.env.AWS_REGION || 'us-east-1'})) : null;
const TableName = process.env.DYNAMODB_TABLE;
const get = async id => { const x = (await client.send(new GetCommand({TableName, Key:{id:String(id)}, ConsistentRead:true}))).Item; return x && {...x,id:Number(x.id)}; };
const put = async (item, condition) => client.send(new PutCommand({TableName,Item:{...item,id:String(item.id)},ConditionExpression:condition}));
if (!cloud) fs.mkdirSync(path.dirname(archivoDb), { recursive: true });

const db = cloud ? null : new DatabaseSync(archivoDb);
if (!cloud) db.exec(`
  CREATE TABLE IF NOT EXISTS productos (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    nombre TEXT NOT NULL,
    precio REAL NOT NULL,
    descripcion TEXT NOT NULL,
    stock INTEGER NOT NULL
  )
`);

fastify.get('/status', async () => {
  return { activo: true, modulo: 'products', puerto: 8003 };
});

const crearProducto = async (req, reply) => {
  const { nombre, name, precio, price, descripcion = '', description = '', stock = 0 } = req.body || {};
  const nombreFinal = nombre || name;
  const precioFinal = precio !== undefined ? precio : price;
  const descFinal = descripcion || description;

  if (!nombreFinal || precioFinal === undefined || isNaN(Number(precioFinal))) {
    return reply.code(400).send({ mensaje: 'Debe enviar nombre y precio valido' });
  }

  if (cloud) {
    const item = {id:randomInt(1,2**48-1),nombre:String(nombreFinal),precio:Number(precioFinal),descripcion:String(descFinal),stock:Number(stock)||0};
    await put(item,'attribute_not_exists(id)'); return reply.code(201).send(item);
  }
  const res = db.prepare(
    'INSERT INTO productos (nombre, precio, descripcion, stock) VALUES (?, ?, ?, ?)'
  ).run(String(nombreFinal), Number(precioFinal), String(descFinal), Number(stock) || 0);

  return reply.code(201).send({
    id: Number(res.lastInsertRowid),
    nombre: nombreFinal,
    precio: Number(precioFinal),
    descripcion: descFinal,
    stock: Number(stock) || 0
  });
};
fastify.post('/products', crearProducto);
fastify.post('/productos', crearProducto);

const listarProductos = async () => {
  if (cloud) { let items=[], key; do { const p=await client.send(new ScanCommand({TableName,ConsistentRead:true,ExclusiveStartKey:key})); items.push(...p.Items.map(x=>({...x,id:Number(x.id)}))); key=p.LastEvaluatedKey; } while(key); return items.sort((a,b)=>a.id-b.id); }
  return db.prepare('SELECT id, nombre, precio, descripcion, stock FROM productos ORDER BY id ASC').all();
};
fastify.get('/products', listarProductos);
fastify.get('/productos', listarProductos);

const obtenerProducto = async (req, reply) => {
  const item = cloud ? await get(req.params.id) : db.prepare('SELECT id, nombre, precio, descripcion, stock FROM productos WHERE id = ?').get(req.params.id);
  if (!item) return reply.code(404).send({ mensaje: 'Producto no encontrado' });
  return item;
};
fastify.get('/products/:id', obtenerProducto);
fastify.get('/productos/:id', obtenerProducto);

const actualizarProducto = async (req, reply) => {
  const { nombre, name, precio, price, descripcion, description, stock } = req.body || {};
  const item = cloud ? await get(req.params.id) : db.prepare('SELECT id, nombre, precio, descripcion, stock FROM productos WHERE id = ?').get(req.params.id);
  if (!item) return reply.code(404).send({ mensaje: 'Producto no encontrado' });

  const nombreFinal = (nombre !== undefined ? nombre : (name !== undefined ? name : item.nombre));
  const precioFinal = (precio !== undefined ? precio : (price !== undefined ? price : item.precio));
  const descFinal = (descripcion !== undefined ? descripcion : (description !== undefined ? description : item.descripcion));
  const stockFinal = (stock !== undefined ? stock : item.stock);

  if (cloud) {
    const updated={id:Number(req.params.id),nombre:String(nombreFinal),precio:Number(precioFinal),descripcion:String(descFinal),stock:Number(stockFinal)};
    try { await put(updated,'attribute_exists(id)'); } catch(e) { if(e.name==='ConditionalCheckFailedException') return reply.code(404).send({mensaje:'Producto no encontrado'}); throw e; } return updated;
  }
  db.prepare(
    'UPDATE productos SET nombre = ?, precio = ?, descripcion = ?, stock = ? WHERE id = ?'
  ).run(String(nombreFinal), Number(precioFinal), String(descFinal), Number(stockFinal), req.params.id);

  return {
    id: Number(req.params.id),
    nombre: nombreFinal,
    precio: Number(precioFinal),
    descripcion: descFinal,
    stock: Number(stockFinal)
  };
};
fastify.put('/products/:id', actualizarProducto);
fastify.put('/productos/:id', actualizarProducto);

const eliminarProducto = async (req, reply) => {
  if (cloud) { const r=await client.send(new DeleteCommand({TableName,Key:{id:String(req.params.id)},ReturnValues:'ALL_OLD'})); if(!r.Attributes) return reply.code(404).send({mensaje:'Producto no encontrado'}); return {mensaje:'Producto eliminado exitosamente'}; }
  const res = db.prepare('DELETE FROM productos WHERE id = ?').run(req.params.id);
  if (res.changes === 0) return reply.code(404).send({ mensaje: 'Producto no encontrado' });
  return { mensaje: 'Producto eliminado exitosamente' };
};
fastify.delete('/products/:id', eliminarProducto);
fastify.delete('/productos/:id', eliminarProducto);

fastify.listen({ port: 8003, host: '0.0.0.0' }, (err) => {
  if (err) {
    console.error(err);
    process.exit(1);
  }
  console.log('Products API escuchando en puerto 8003');
});
