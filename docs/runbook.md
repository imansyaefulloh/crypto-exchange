# Runbook

How to run the exchange on a public server. Every command starts in the folder of this repository on the server, unless it says otherwise.

The server needs Docker with Compose, Nginx, and about 4.4 GB of free memory. It doesn't need Go or Node, because GitHub builds the images.

To keep the commands short, set this once per login:

```bash
alias dc='docker compose -f deploy/compose.prod.yml'
```

## Deploy for the first time

1. Point the DNS record of your domain to the server. Set up an SMTP provider and verify your domain there.
2. Get the files. Docker reads the settings from `deploy/`.

   ```bash
   git clone https://github.com/imansyaefulloh/crypto-exchange.git && cd crypto-exchange
   ```

3. Create the settings and fill them in. `VERSION` is the full id of a commit whose release workflow has finished.

   ```bash
   cp deploy/.env.example deploy/.env && chmod 600 deploy/.env
   ```

4. Check that port 3000 is free. If it isn't, change `WEB_PORT`, and use the new port in step 6 too. This command must print nothing:

   ```bash
   ss -ltn 'sport = :3000' | grep LISTEN
   ```

5. Start everything and wait until it is healthy.

   ```bash
   dc up -d --wait
   ```

6. Get a certificate, and add the site to Nginx as a **new** file. Don't change the files of other sites.

   ```bash
   sudo certbot certonly --nginx -d exchange.example.com
   sudo cp deploy/nginx/exchange.conf.example /etc/nginx/sites-available/exchange.example.com
   sudo nano /etc/nginx/sites-available/exchange.example.com   # replace the domain and the port
   sudo ln -s ../sites-available/exchange.example.com /etc/nginx/sites-enabled/
   sudo nginx -t && sudo systemctl reload nginx
   ```

   Reload only if `nginx -t` reports no problem. A broken file would affect every site on the server. To take the site away again, remove the link in `sites-enabled` and reload.

7. Run the smoke test below.

## Smoke test

From your own computer:

1. Open the site. The address bar shows a valid certificate, and the prices on the trading page move.
2. Register with a real email address, open the link, and log in.
3. Deposit 1,000 USDT, buy 0.01 BTC at the market price, and close the position.
4. Open the other sites on the server. They must still work.
5. Scan the server. Only the ports that were open before may answer, usually 22, 80, and 443:

   ```bash
   nmap -Pn -p- exchange.example.com
   ```

## Update

The new version starts after its database migrations. The site is away for a few seconds, and browsers connect again by themselves.

```bash
git switch main && git pull
nano deploy/.env   # set VERSION to the new commit
dc pull && dc up -d --wait
```

Update only while the engine is healthy (`dc ps`). It saves its state when it stops, so the new version never repeats old commands with new rules.

Write down the old `VERSION`. You need it to go back.

## Roll back

Set `VERSION` to the old commit and start it:

```bash
git checkout <old commit>
nano deploy/.env
dc up -d --wait
```

A rollback doesn't undo database migrations. That is safe as long as migrations only add things, so remove a column only in a later version than the code that stops using it.

## Make someone an admin

The person registers first. Only this command can grant the role, so nobody can get it through the website:

```bash
dc run --rm admin ana@example.com
```

They then see under **Admin** what the bots do, and who moved the market.

## Open Grafana

Grafana has no public port. This command, on **your own computer**, builds a private tunnel to it:

```bash
ssh -L 3001:$(ssh you@server "docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' crypto-exchange-grafana-1"):3000 you@server
```

Keep it running and open http://localhost:3001. The user is `admin`, and the password is `GRAFANA_PASSWORD` in `deploy/.env`. The address inside Docker can change when Grafana restarts. If the tunnel stops working, start it again.

## When an alert fires

| Alert | What it means | What to do |
|---|---|---|
| Service down | A program doesn't answer | `dc ps`, then `dc logs --tail 100 <service>`. Docker restarts it by itself, so look for the reason |
| Service is behind in Kafka | Results reach users late | Look at the CPU and memory of the server, then at the logs of the service |
| Ledger mismatch | The engine and the ledger disagree about money | Don't delete anything. Look for `ledger mismatch` in the logs of the worker, which name the account. This is always a bug |
| Negative insurance fund | Liquidations cost more than the fund had | Possible after a very fast crash. Trading goes on, and later liquidation fees refill it |
| Disk almost full | Less than 20% is free | `docker system df`. Old images are the usual reason: `docker image prune -a --filter "label=org.opencontainers.image.title=crypto-exchange" --filter "until=240h"` removes only ours |

## After a restart of the server

Everything starts by itself. The engine may stop a few times until Kafka is ready, which is normal. It then loads its last snapshot and repeats the commands that came later, so no order is lost.

## Copy the database

The project makes no backups, because the money is fake. Before a risky change, make a copy by hand and keep it private: it contains email addresses.

```bash
dc exec -T postgres pg_dump -U exchange -Fc exchange > exchange.dump && chmod 600 exchange.dump
```

## Start again from nothing

**This deletes every user, order, and balance forever.** The engine, Kafka, and the database belong together, so never delete only one of them.

```bash
dc down -v
```

## Remove the site

```bash
sudo rm /etc/nginx/sites-enabled/exchange.example.com && sudo nginx -t && sudo systemctl reload nginx
dc down      # add -v to delete the data too
```
