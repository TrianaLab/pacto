// The service's HTTP API: replace the items handlers with its own. Pacto
// wires the database the postgresql offering provisions for the
// configuration database into DATABASE_HOST, DATABASE_PORT,
// DATABASE_DBNAME, DATABASE_USER and DATABASE_PASSWORD (and DATABASE_URI).
//
//   GET /healthz     200 when the database answers, 503 otherwise
//   PUT /items/{id}  stores the request body as item id
//   GET /items/{id}  answers item id, 404 when there is none
using Npgsql;

static string Env(string name) => Environment.GetEnvironmentVariable(name) ?? "";

// The table the items handlers read; replace it with the service's migrations.
const string Schema = "CREATE TABLE IF NOT EXISTS items (id text PRIMARY KEY, value text NOT NULL)";

var db = NpgsqlDataSource.Create(new NpgsqlConnectionStringBuilder
{
    Host = Env("DATABASE_HOST"),
    Port = int.TryParse(Env("DATABASE_PORT"), out var port) ? port : 5432,
    Database = Env("DATABASE_DBNAME"),
    Username = Env("DATABASE_USER"),
    Password = Env("DATABASE_PASSWORD"),
}.ConnectionString);

var app = WebApplication.CreateBuilder(args).Build();

app.MapGet("/healthz", async () =>
{
    try
    {
        await db.CreateCommand("SELECT 1").ExecuteScalarAsync();
        return Results.Text("ok\n");
    }
    catch (NpgsqlException e)
    {
        return Results.Text(e.Message, statusCode: 503);
    }
});

app.MapPut("/items/{id}", async (string id, HttpRequest req) =>
{
    var value = await new StreamReader(req.Body).ReadToEndAsync();
    await db.CreateCommand(Schema).ExecuteNonQueryAsync();
    await using var cmd = db.CreateCommand("INSERT INTO items (id, value) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET value = excluded.value");
    cmd.Parameters.AddWithValue(id);
    cmd.Parameters.AddWithValue(value);
    await cmd.ExecuteNonQueryAsync();
    return Results.NoContent();
});

app.MapGet("/items/{id}", async (string id) =>
{
    await db.CreateCommand(Schema).ExecuteNonQueryAsync();
    await using var cmd = db.CreateCommand("SELECT value FROM items WHERE id = $1");
    cmd.Parameters.AddWithValue(id);
    return await cmd.ExecuteScalarAsync() is string value ? Results.Text(value) : Results.NotFound();
});

app.Run("http://0.0.0.0:8080");
