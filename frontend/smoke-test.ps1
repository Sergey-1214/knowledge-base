$ErrorActionPreference = 'Stop'
$tag = [guid]::NewGuid().ToString('N')
$email = "codex-test-$tag@example.com"
$password = 'FrontEndTest!2026'
$uploadPath = Join-Path $env:TEMP "kb-$tag.txt"
$downloadPath = Join-Path $env:TEMP "kb-$tag-downloaded.txt"
Add-Type -AssemblyName System.Net.Http
$http = [System.Net.Http.HttpClient]::new()

try {
  $response = Invoke-WebRequest -Uri 'http://localhost:3000/' -UseBasicParsing
  if ($response.StatusCode -ne 200 -or $response.Content -notmatch '/assets/index-') { throw 'Frontend HTML failed' }
  $bundle = [regex]::Match($response.Content, '/assets/index-[^" ]+\.js').Value
  $js = Invoke-WebRequest -Uri "http://localhost:3000$bundle" -UseBasicParsing
  if ($js.StatusCode -ne 200 -or $js.Content.Length -lt 10000) { throw 'React bundle failed' }
  'FRONTEND: HTML and React bundle OK'

  $body = @{ email = $email; password = $password } | ConvertTo-Json
  $registered = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/register' -ContentType 'application/json' -Body $body
  if ($registered.email -ne $email) { throw 'Registration returned incorrect user' }
  'REGISTER: OK'
  $tokens = Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/login' -ContentType 'application/json' -Body $body
  if (-not $tokens.access_token -or -not $tokens.refresh_token) { throw 'Login returned no tokens' }
  'LOGIN: OK'

  $expected = "Frontend upload round trip $tag"
  [IO.File]::WriteAllText($uploadPath, $expected, [Text.Encoding]::UTF8)
  $http.DefaultRequestHeaders.Authorization = [System.Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer', $tokens.access_token)
  $form = [System.Net.Http.MultipartFormDataContent]::new()
  $part = [System.Net.Http.ByteArrayContent]::new([IO.File]::ReadAllBytes($uploadPath))
  $part.Headers.ContentType = [System.Net.Http.Headers.MediaTypeHeaderValue]::Parse('text/plain')
  $form.Add($part, 'file', [IO.Path]::GetFileName($uploadPath))
  $uploadedResponse = $http.PostAsync('http://localhost:8080/documents', $form).GetAwaiter().GetResult()
  if (-not $uploadedResponse.IsSuccessStatusCode) { throw "Upload failed: $([int]$uploadedResponse.StatusCode)" }
  $document = $uploadedResponse.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json
  if ($document.status -ne 'ready') { throw "Unexpected upload status: $($document.status)" }
  'UPLOAD: file accepted and stored with ready status'

  $listResponse = $http.GetAsync('http://localhost:8080/documents?page=1&page_size=20').GetAwaiter().GetResult()
  $list = $listResponse.Content.ReadAsStringAsync().GetAwaiter().GetResult() | ConvertFrom-Json
  if (-not ($list.items | Where-Object id -eq $document.id)) { throw 'Uploaded document missing from list' }
  'LIST: uploaded file appears in the account'

  $downloadResponse = $http.GetAsync("http://localhost:8080/documents/$($document.id)").GetAwaiter().GetResult()
  if (-not $downloadResponse.IsSuccessStatusCode) { throw 'Download endpoint failed' }
  $downloadBytes = $downloadResponse.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
  [IO.File]::WriteAllBytes($downloadPath, $downloadBytes)
  if ([IO.File]::ReadAllText($downloadPath, [Text.Encoding]::UTF8) -ne $expected) { throw 'Downloaded file differs from upload' }
  'DOWNLOAD: downloaded bytes match the uploaded file'

  $logoutBody = @{ refresh_token = $tokens.refresh_token } | ConvertTo-Json
  $logoutRequest = [System.Net.HttpWebRequest]::Create('http://localhost:8080/logout')
  $logoutRequest.Method = 'POST'
  $logoutRequest.ContentType = 'application/json'
  $logoutBytes = [Text.Encoding]::UTF8.GetBytes($logoutBody)
  $logoutRequest.ContentLength = $logoutBytes.Length
  $logoutStream = $logoutRequest.GetRequestStream()
  $logoutStream.Write($logoutBytes, 0, $logoutBytes.Length)
  $logoutStream.Dispose()
  $logout = $logoutRequest.GetResponse()
  if ([int]$logout.StatusCode -ne 204) { throw "Logout failed: $([int]$logout.StatusCode)" }
  'LOGOUT: refresh token revoked'
}
finally {
  $http.Dispose()
  Remove-Item -LiteralPath $uploadPath,$downloadPath -Force -ErrorAction SilentlyContinue
}
