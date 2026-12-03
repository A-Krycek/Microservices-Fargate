import software.amazon.awssdk.services.dynamodb.DynamoDbClient;
import software.amazon.awssdk.services.dynamodb.model.*;
import java.util.Map;
import java.util.concurrent.ThreadLocalRandom;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.sql.*;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.util.concurrent.Executors;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public class ServidorAuth {
    private static final boolean CLOUD = "dynamodb".equals(System.getenv("DB_TYPE"));
    private static final DynamoDbClient DDB = CLOUD ? DynamoDbClient.create() : null;
    private static final String TABLE = System.getenv("DYNAMODB_TABLE");
    private static AttributeValue av(String s) { return AttributeValue.builder().s(s).build(); }
    private static final String RUTA_DB = System.getenv().getOrDefault("SQLITE_FILE", "/datos/auth.db");
    private static final String CORREO_BASE = "usuario@correo.com";
    private static final String CLAVE_BASE = "clave123";

    public static void main(String[] args) throws Exception {
        if (!CLOUD) {
        Path rutaPadre = Path.of(RUTA_DB).getParent();
        if (rutaPadre != null) {
            Files.createDirectories(rutaPadre);
        }
        prepararTabla();
        }

        HttpServer http = HttpServer.create(new InetSocketAddress(8001), 0);
        http.setExecutor(Executors.newFixedThreadPool(4));
        http.createContext("/status", ServidorAuth::verificarEstado);
        http.createContext("/auth/status", ServidorAuth::verificarEstado);
        http.createContext("/auth/login", ServidorAuth::procesarLogin);
        http.createContext("/login", ServidorAuth::procesarLogin);
        http.createContext("/auth/historial", ServidorAuth::listarHistorial);
        http.createContext("/historial", ServidorAuth::listarHistorial);
        http.start();
        System.out.println("Auth escuchando en puerto 8001");

        // Mantener hilo principal vivo permanentemente
        Thread.currentThread().join();
    }

    private static Connection conectar() throws SQLException {
        return DriverManager.getConnection("jdbc:sqlite:" + RUTA_DB);
    }

    private static void prepararTabla() throws SQLException {
        try (Connection c = conectar(); Statement st = c.createStatement()) {
            st.execute("""
                CREATE TABLE IF NOT EXISTS accesos (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    correo TEXT NOT NULL,
                    autorizado INTEGER NOT NULL,
                    momento TEXT NOT NULL
                )
            """);
        }
    }

    private static void verificarEstado(HttpExchange req) throws IOException {
        if (!"GET".equalsIgnoreCase(req.getRequestMethod())) {
            responder(req, 405, "{\"mensaje\":\"Metodo no soportado\"}");
            return;
        }
        responder(req, 200, "{\"activo\":true,\"modulo\":\"auth\",\"puerto\":8001}");
    }

    private static void procesarLogin(HttpExchange req) throws IOException {
        if (!"POST".equalsIgnoreCase(req.getRequestMethod())) {
            responder(req, 405, "{\"mensaje\":\"Metodo no soportado\"}");
            return;
        }
        String texto = new String(req.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
        String correo = leerValor(texto, "correo");
        if (correo.isEmpty()) correo = leerValor(texto, "email");
        if (correo.isEmpty()) correo = leerValor(texto, "usuario");

        String clave = leerValor(texto, "clave");
        if (clave.isEmpty()) clave = leerValor(texto, "password");
        if (clave.isEmpty()) clave = leerValor(texto, "credencial");

        boolean ok = CORREO_BASE.equals(correo) && CLAVE_BASE.equals(clave);

        if (CLOUD) {
            try {
                DDB.putItem(PutItemRequest.builder().tableName(TABLE).conditionExpression("attribute_not_exists(id)").item(Map.of(
                    "id", av(Long.toString(ThreadLocalRandom.current().nextLong(1, 1L<<52))),
                    "correo", av(correo.isEmpty()?"desconocido":correo),
                    "autorizado", AttributeValue.builder().bool(ok).build(),
                    "momento", av(LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss")))
                )).build());
            } catch (Exception ex) { ex.printStackTrace(); responder(req,500,"{\"mensaje\":\"Fallo DynamoDB\"}"); return; }
        } else try (Connection c = conectar();
             PreparedStatement ps = c.prepareStatement("INSERT INTO accesos (correo, autorizado, momento) VALUES (?, ?, ?)")) {
            ps.setString(1, correo.isEmpty() ? "desconocido" : correo);
            ps.setInt(2, ok ? 1 : 0);
            ps.setString(3, LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss")));
            ps.executeUpdate();
        } catch (SQLException ex) {
            responder(req, 500, "{\"mensaje\":\"Fallo al guardar en SQLite: " + limpiar(ex.getMessage()) + "\"}");
            return;
        }

        if (ok) {
            responder(req, 200, "{\"acceso\":true,\"detalle\":\"Credenciales validas\",\"correo\":\"" + limpiar(correo) + "\"}");
        } else {
            responder(req, 401, "{\"acceso\":false,\"detalle\":\"Credenciales invalidas\"}");
        }
    }

    private static void listarHistorial(HttpExchange req) throws IOException {
        if (!"GET".equalsIgnoreCase(req.getRequestMethod())) {
            responder(req, 405, "{\"mensaje\":\"Metodo no soportado\"}");
            return;
        }
        StringBuilder sb = new StringBuilder("[");
        if (CLOUD) {
            try {
                boolean inicio = true;
                for (Map<String,AttributeValue> x : DDB.scanPaginator(ScanRequest.builder().tableName(TABLE).consistentRead(true).build()).items()) {
                    if (!inicio) sb.append(","); inicio=false;
                    sb.append(String.format("{\"id\":%s,\"correo\":\"%s\",\"autorizado\":%b,\"momento\":\"%s\"}",x.get("id").s(),limpiar(x.get("correo").s()),x.get("autorizado").bool(),limpiar(x.get("momento").s())));
                }
            } catch(Exception ex) { ex.printStackTrace(); responder(req,500,"{\"mensaje\":\"Fallo DynamoDB\"}"); return; }
        } else try (Connection c = conectar();
             Statement st = c.createStatement();
             ResultSet rs = st.executeQuery("SELECT id, correo, autorizado, momento FROM accesos ORDER BY id DESC")) {
            boolean inicio = true;
            while (rs.next()) {
                if (!inicio) sb.append(",");
                inicio = false;
                sb.append(String.format(
                    "{\"id\":%d,\"correo\":\"%s\",\"autorizado\":%b,\"momento\":\"%s\"}",
                    rs.getInt("id"), limpiar(rs.getString("correo")), rs.getInt("autorizado") == 1, rs.getString("momento")
                ));
            }
        } catch (SQLException ex) {
            responder(req, 500, "{\"mensaje\":\"Fallo al leer SQLite: " + limpiar(ex.getMessage()) + "\"}");
            return;
        }
        sb.append("]");
        responder(req, 200, sb.toString());
    }

    private static String leerValor(String json, String clave) {
        if (json == null) return "";
        Pattern p = Pattern.compile("\"" + Pattern.quote(clave) + "\"\\s*:\\s*\"([^\"]*)\"");
        Matcher m = p.matcher(json);
        return m.find() ? m.group(1) : "";
    }

    private static String limpiar(String s) {
        if (s == null) return "";
        return s.replace("\\", "\\\\").replace("\"", "\\\"");
    }

    private static void responder(HttpExchange req, int codigo, String cuerpo) throws IOException {
        byte[] data = cuerpo.getBytes(StandardCharsets.UTF_8);
        req.getResponseHeaders().set("Content-Type", "application/json; charset=utf-8");
        req.sendResponseHeaders(codigo, data.length);
        req.getResponseBody().write(data);
        req.close();
    }
}
