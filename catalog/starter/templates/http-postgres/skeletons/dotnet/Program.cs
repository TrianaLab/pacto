// The service's HTTP API: replace the handlers with its own. DATABASE_URL
// names the database the postgresql offering provisions.
var app = WebApplication.CreateBuilder(args).Build();
app.MapGet("/healthz", () =>
    Environment.GetEnvironmentVariable("DATABASE_URL") is null ? Results.StatusCode(503) : Results.Ok());
app.Run("http://0.0.0.0:8080");
