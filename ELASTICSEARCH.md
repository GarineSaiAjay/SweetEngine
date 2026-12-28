sweet & elasticsearch
===================

Prerequisites
-------------

- elasticsearch
- kibana (Get it here: http://www.elasticsearch.org/overview/kibana/)
- sweet


elasticsearch
-------------

The default elasticsearch configuration is just fine for most workloads. You won't need clustering, sharding or something like that.

In this example we're installing it on our sweet replay server which gives us the elasticsearch listener on _http://localhost:9200_


kibana
------

Kibana (elasticsearch analytics web-ui) is just as simple. 
Download it, extract it and serve it via a simple webserver.
(Could be nginx or apache)

You could also use a shell, ```cd``` into the kibana directory and start a little quick and dirty python webserver with:

```
python -m SimpleHTTPServer 8000
```

In this example we're also choosing the sweet replay server as our kibana host. If you choose a different server you'll have to point kibana to your elasticsearch host.


sweet
---

Start your sweet replay server with elasticsearch option:

```
./sweet --input-raw :8000 --output-http http://staging.com  --output-http-elasticsearch localhost:9200/sweet
```


(You don't have to create the index upfront. That will be done for you automatically)


Now visit your kibana url, load the predefined dashboard from the gist https://gist.github.com/gottwald/b2c875037f24719a9616 and watch the data rush in.


Troubleshooting
---------------

The replay process may complain about __too many open files__.
That's because your typical linux shell has a small open files soft limit at 1024.
You can easily raise that when you do this before starting your _sweet replay_ process:

```
ulimit -n 64000
```

Please be aware, this is not a permanent setting. It's just valid for the following jobs you start from that shell.

We reached the 1024 limit in our tests with a ubuntu box replaying about 9000 requests per minute. (We had very slow responses there, should be way more with fast responses)
