# 1. Clear apt cache (often hundreds of MBs)
sudo apt-get clean

# 2. Clear systemd journal logs (safe to do)
sudo journalctl --vacuum-time=1s

# 3. Prune Docker images (not just containers) to free up GBs on /var
# WARNING: This deletes all stopped containers and unused images.
docker system prune -a -f --volumes