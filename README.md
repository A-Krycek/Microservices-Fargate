# Arquitectura de Microservicios con APIs Multilenguaje, SQLite y Docker

Implementación de una arquitectura basada en cuatro microservicios independientes desarrollados en **Python**, **Java**, **Go** y **JavaScript (Node.js)**. Cada servicio administra su propia base de datos relacional **SQLite**, se encuentra contenerizado de forma independiente mediante **Docker** y sus datos persisten mediante **volúmenes de Docker Compose**.

---

## 1. Distribución de Servicios

| API | Lenguaje / Framework | Puerto | Base SQLite | Volumen Persistente | Responsabilidad |
| :--- | :--- | :---: | :---: | :---: | :--- |
| **Users API** | Python 3.12 (Flask + Gunicorn) | `8000` | `users.db` | `vol_users` | Gestión y CRUD de usuarios |
| **Auth API** | Java 21 (HttpServer nativo + JDBC) | `8001` | `auth.db` | `vol_auth` | Autenticación y registro de sesiones |
| **Orders API** | Go 1.24 (net/http nativo) | `8002` | `orders.db` | `vol_orders` | Gestión y CRUD de pedidos |
| **Products API**| Node.js 22 (Fastify + SQLite nativo) | `8003` | `products.db` | `vol_products` | Gestión y CRUD de productos |

---

## 2. Estructura del Repositorio

```text
Microservices-Fargate/
├── .github/workflows/
│   ├── deploy.yml               # Compilación y publicación en Amazon ECR vía OIDC
│   └── test-sqlite.yml          # Pruebas automáticas con Docker Compose y SQLite
├── docker-compose.yml           # Orquestación local de los 4 servicios y 4 volúmenes
├── deploy.sh                    # Despliegue automatizado en ECS Fargate y CloudWatch
├── endpoints.sh                 # Consulta de IPs públicas actuales en ECS Fargate
├── test.sh                      # Pruebas funcionales CRUD y autenticación
├── cleanup.sh                   # Eliminación de recursos del laboratorio en AWS
├── README.md                    # Documentación y guía de uso
├── servicio-usuarios/           # Users API (Python)
│   ├── app.py
│   ├── requirements.txt
│   └── Dockerfile
├── servicio-auth/               # Auth API (Java)
│   ├── ServidorAuth.java
│   ├── pom.xml
│   └── Dockerfile
├── servicio-pedidos/            # Orders API (Go)
│   ├── main.go
│   ├── go.mod
│   └── Dockerfile
└── servicio-productos/          # Products API (JavaScript)
    ├── index.js
    ├── package.json
    └── Dockerfile
```

---

## 3. Instrucciones para Ejecutar la Arquitectura

### 3.1. Iniciar los 4 microservicios
Construir y levantar todos los contenedores en segundo plano:
```bash
docker compose up --build -d
```

### 3.2. Verificar estado de los contenedores
```bash
docker compose ps
```

### 3.3. Visualizar logs
Para ver los logs de todos los servicios:
```bash
docker compose logs
```
O de un servicio en particular:
```bash
docker compose logs users-api
docker compose logs auth-api
docker compose logs orders-api
docker compose logs products-api
```

### 3.4. Detener la arquitectura manteniendo la persistencia
```bash
docker compose down
```
*(Los datos almacenados en los volúmenes SQLite se mantendrán intactos al volver a levantar los servicios).*

---

## 4. Guía de Pruebas de Endpoints (HTTP / JSON)

### 4.1. Users API (Puerto 8000)

- **Consultar estado:**
  ```bash
  curl http://localhost:8000/status
  ```
- **Registrar usuario (POST):**
  ```bash
  curl -X POST http://localhost:8000/users -H "Content-Type: application/json" -d '{"nombre":"Carlos Santana","correo":"carlos@correo.com","credencial":"pass123"}'
  ```
- **Consultar lista de usuarios (GET):**
  ```bash
  curl http://localhost:8000/users
  ```
- **Consultar usuario por ID (GET):**
  ```bash
  curl http://localhost:8000/users/1
  ```
- **Actualizar información de usuario (PUT):**
  ```bash
  curl -X PUT http://localhost:8000/users/1 -H "Content-Type: application/json" -d '{"nombre":"Carlos Santana Actualizado","correo":"carlos@correo.com","credencial":"nuevaClave456"}'
  ```
- **Eliminar usuario (DELETE):**
  ```bash
  curl -X DELETE http://localhost:8000/users/1
  ```

---

### 4.2. Auth API (Puerto 8001)

- **Consultar estado:**
  ```bash
  curl http://localhost:8001/status
  ```
- **Login exitoso con credenciales válidas (POST):**
  ```bash
  curl -X POST http://localhost:8001/auth/login -H "Content-Type: application/json" -d '{"correo":"usuario@correo.com","clave":"clave123"}'
  ```
  *Respuesta:* `{"acceso":true,"detalle":"Credenciales validas","correo":"usuario@correo.com"}` (HTTP 200)

- **Login con credenciales inválidas (POST):**
  ```bash
  curl -X POST http://localhost:8001/auth/login -H "Content-Type: application/json" -d '{"correo":"usuario@correo.com","clave":"clave_erronea"}'
  ```
  *Respuesta:* `{"acceso":false,"detalle":"Credenciales invalidas"}` (HTTP 401)

- **Consultar historial de intentos en `auth.db` (GET):**
  ```bash
  curl http://localhost:8001/auth/historial
  ```

---

### 4.3. Orders API (Puerto 8002)

- **Consultar estado:**
  ```bash
  curl http://localhost:8002/status
  ```
- **Crear pedido (POST):**
  ```bash
  curl -X POST http://localhost:8002/orders -H "Content-Type: application/json" -d '{"cliente":"Empresa ACME","producto":"Teclado Mecanico","cantidad":3}'
  ```
- **Consultar todos los pedidos (GET):**
  ```bash
  curl http://localhost:8002/orders
  ```
- **Consultar pedido por ID (GET):**
  ```bash
  curl http://localhost:8002/orders/1
  ```
- **Actualizar estado de pedido (PUT):**
  ```bash
  curl -X PUT http://localhost:8002/orders/1 -H "Content-Type: application/json" -d '{"estado":"despachado"}'
  ```
- **Eliminar pedido (DELETE):**
  ```bash
  curl -X DELETE http://localhost:8002/orders/1
  ```

---

### 4.4. Products API (Puerto 8003)

- **Consultar estado:**
  ```bash
  curl http://localhost:8003/status
  ```
- **Registrar producto (POST):**
  ```bash
  curl -X POST http://localhost:8003/products -H "Content-Type: application/json" -d '{"nombre":"Mouse Inalambrico","precio":25.5,"descripcion":"Sensor optico 1600 DPI","stock":15}'
  ```
- **Consultar lista de productos (GET):**
  ```bash
  curl http://localhost:8003/products
  ```
- **Consultar producto por ID (GET):**
  ```bash
  curl http://localhost:8003/products/1
  ```
- **Actualizar producto (PUT):**
  ```bash
  curl -X PUT http://localhost:8003/products/1 -H "Content-Type: application/json" -d '{"precio":22.0,"stock":12}'
  ```
- **Eliminar producto (DELETE):**
  ```bash
  curl -X DELETE http://localhost:8003/products/1
  ```

---

## 5. Demostración de Persistencia

1. Registrar datos en las APIs mediante solicitudes POST.
2. Detener y remover los contenedores:
   ```bash
   docker compose down
   ```
3. Volver a encender los servicios:
   ```bash
   docker compose up -d
   ```
4. Consultar los endpoints mediante solicitudes GET (`/users`, `/orders`, `/products`, `/auth/historial`). Se comprueba que los registros se mantienen almacenados gracias a los volúmenes independientes.

## AWS Fargate

Las mismas APIs seleccionan SQLite (DB_TYPE=sqlite, por defecto) o DynamoDB (DB_TYPE=dynamodb, AWS_REGION=us-east-1, DYNAMODB_TABLE). Las tablas existentes requieren clave id de tipo String. Los IDs cloud son enteros aleatorios representados como cadenas en DynamoDB; no son secuenciales. Auth conserva las credenciales de demostración originales; no usar datos reales ni exponer este laboratorio a Internet abierto. Los usuarios originales guardan credenciales sin hash; es una limitación del ejercicio.

Prueba SQLite: `export DOCKER_BUILDKIT=0; export COMPOSE_PARALLEL_LIMIT=1; docker compose up -d --build` (si falta espacio, usar Codespaces). `bash test.sh` ejecuta CRUD y login. Antes de desplegar, detener Compose con `docker compose down` (sin -v conserva datos).

AWS: requiere AWS CLI autenticado, Docker, VPC predeterminada con subred pública, permisos IAM/ECR/ECS/EC2/Logs y cuatro tablas activas. `export ACCESS_CIDR=TU_IP_PUBLICA/32` (IP del equipo que realizará pruebas); `bash deploy.sh`. Construye y publica secuencialmente; si falta espacio, usar otro entorno de compilación. Cada servicio tiene su propio rol de tarea y tabla. `bash endpoints.sh` muestra IPs actuales; exportar USERS_URL, AUTH_URL, ORDERS_URL, PRODUCTS_URL con las URLs mostradas y ejecutar `bash test.sh` desde el equipo autorizado. No publicar credenciales AWS. Para persistencia, crear un registro, guardar su ID, ejecutar `aws ecs update-service --cluster microservices-fargate --service microservices-fargate-users --force-new-deployment`, esperar con `aws ecs wait services-stable --cluster microservices-fargate --services microservices-fargate-users`, obtener nueva IP con endpoints.sh y consultar el mismo ID. Revisar logs con `aws logs tail /ecs/microservices-fargate-users`. Repetir para otros servicios según corresponda. El despliegue genera costos. `bash cleanup.sh` elimina recursos del laboratorio y conserva tablas; `DELETE_TABLES=yes bash cleanup.sh` también elimina las tablas y sus datos. Revisar recursos restantes en AWS si algún comando falla.
