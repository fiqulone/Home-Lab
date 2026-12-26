import datetime
import unittest
from unittest.mock import patch

from app_firewall import desired, reconcile, scope


class FirewallTest(unittest.TestCase):
    def test_local_rules(self):
        now = datetime.datetime.now(datetime.UTC)
        app = dict(Name="demo", Reviewed=True, Port=18080, LAN="192.168.1.2", Source="192.168.1.0/24",
                   Digest="sha256:" + "1" * 64, Until=(now + datetime.timedelta(hours=1)).isoformat())
        revision = "A" * 26
        container = {"Name": "/hl-demo-" + revision,
                     "Config": {"Labels": {"homelabs.revision": revision},
                                "Image": "docker.io/library/adminer@" + app["Digest"]},
                     "State": {"Running": True, "Health": {"Status": "healthy"}},
                     "HostConfig": {"PortBindings": {"8080/tcp": [{"HostIp": "127.0.0.1", "HostPort": "18080"}]}}}
        wanted = desired([app], [container], now)
        self.assertFalse(desired([app], [dict(container, Name="/hl-demo-" + revision.lower())], now))
        self.assertEqual(wanted, {("demo", "192.168.1.2", 18080, "192.168.1.0/24")})
        self.assertFalse(desired([app], [container], now + datetime.timedelta(hours=2)))
        container["State"]["Running"] = False
        self.assertFalse(desired([app], [container], now))
        self.assertFalse(desired([app], [], now))
        status = "Status: active\n22/tcp ALLOW Anywhere\n"
        manual = status + "192.168.1.2 18080/tcp ALLOW 192.168.1.0/24"
        owned = manual + " # homelabs:demo"
        args = ["allow", "proto", "tcp", "from", app["Source"], "to", app["LAN"], "port", "18080"]
        with patch("app_firewall.run") as run:
            reconcile(manual, wanted)
            reconcile(manual, set())
            reconcile(owned, wanted)
            run.assert_not_called()
            reconcile(status, wanted)
            run.assert_called_once_with("ufw", *args, "comment", "homelabs:demo")
            run.reset_mock()
            reconcile(owned, set())
            run.assert_called_once_with("ufw", "delete", *args)

    def test_forbidden(self):
        for source in ("0.0.0.0/0", "10.0.0.0/8", "8.8.8.8"):
            with self.assertRaises(ValueError):
                scope("demo", "10.1.2.3", 18080, source)
        with self.assertRaises(RuntimeError):
            reconcile("Status: inactive", set())
