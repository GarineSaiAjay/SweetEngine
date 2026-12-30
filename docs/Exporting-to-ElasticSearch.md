# Exporting results to Elasticsearch

`sweet` can store one document for each replayed request, with the request and
what the test system answered.

```sh
sweet --input-file day.sweet --output-http http://staging.example.com \
  --output-http-track-response \
  --output-http-elasticsearch http://localhost:9200/sweet
```

Both of these are required:

- `--output-http-track-response`, without which nothing is exported;
- the full address, with `http://` and an index name.

> **Compatibility.** This export comes from GoReplay and uses an old bulk format
> with a document type. Current Elasticsearch releases no longer accept types, so
> expect it to work only with old ones. It has not been tested against a server
> in this project. For a current server, have [middleware](Middleware.md) send
> the data instead.

Documents are sent in batches, so the last few may be lost when `sweet` stops.

## Fields

| Field | From |
|---|---|
| `Req_URL`, `Req_Method` | Request line |
| `Req_User-Agent`, `Req_Accept`, `Req_Accept-Language`, `Req_Accept-Encoding`, `Req_Cookies`, `Req_Connection`, `Req_If-Modified-Since` | Request headers |
| `Resp_Status`, `Resp_Status-Code`, `Resp_Proto` | Status line |
| `Resp_Content-Type`, `Resp_Content-Length`, `Resp_Content-Encoding`, `Resp_Transfer-Encoding`, `Resp_Cache-Control`, `Resp_Expires`, `Resp_Vary`, `Resp_Set-Cookie` | Response headers |
| `RTT` | Time the replayed request took |
| `Timestamp` | When the document was made |

Cookies are included, so protect the index.
