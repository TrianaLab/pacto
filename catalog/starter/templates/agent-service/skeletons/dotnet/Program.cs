// The agent: replace Answer with its own work. MODEL_ENDPOINT and MODEL_NAME
// come from the model offering's status; the service account token at
// MODEL_TOKEN_FILE is the bearer token.
using System.Net.Http.Json;

static async Task<string> Answer(string question)
{
    var token = (await File.ReadAllTextAsync(Environment.GetEnvironmentVariable("MODEL_TOKEN_FILE")!)).Trim();
    using var http = new HttpClient();
    http.DefaultRequestHeaders.Authorization = new("Bearer", token);
    var res = await http.PostAsJsonAsync(Environment.GetEnvironmentVariable("MODEL_ENDPOINT") + "/chat/completions",
        new { model = Environment.GetEnvironmentVariable("MODEL_NAME"), messages = new[] { new { role = "user", content = question } } });
    return await res.Content.ReadAsStringAsync();
}
