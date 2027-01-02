"""Unit tests for policy checks. No host command or socket is used."""
import importlib.util
from pathlib import Path
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("gateway", Path(__file__).resolve().parents[1] / "gateway-linux.py")
gateway = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gateway)


def items(attached):
    result = []
    for name in ("input", "forward"):
        result.append({"chain": {"name": name, "hook": name, "prio": 0, "policy": "drop", "type": "filter"}})
        if attached:
            result.append({"chain": {"name": "pl4_" + name}})
            result.append({"rule": {"chain": name, "handle": len(result), "family": "inet", "table": "pathloom_host",
                                    "comment": "pathloom-ipv4-" + name, "expr": [{"jump": {"target": "pl4_" + name}}]}})
        result.append({"rule": {"chain": name, "expr": [{"accept": None}]}})
    return result


class TestController(unittest.TestCase):
    def test_exact_hooks(self):
        self.assertEqual(gateway.check_host(items(False), "pathloom_host", False), {})
        self.assertEqual(gateway.check_host(items(True), "pathloom_host", True), {"input": 2, "forward": 6})
        for malformed in (items(True), items(False)):
            malformed[0]["chain"]["policy"] = "accept"
            with self.assertRaises(gateway.Refusal):
                gateway.check_host(malformed, "pathloom_host", len(malformed) == 8)
        reordered = items(True)
        reordered[2], reordered[3] = reordered[3], reordered[2]
        with self.assertRaises(gateway.Refusal):
            gateway.check_host(reordered, "pathloom_host", True)
        with self.assertRaises(gateway.Refusal):
            gateway.check_host(items(True), "other", True)
        with self.assertRaises(gateway.Refusal):
            gateway.check_host(items(True), "pathloom_host", False)

    def test_no_foreign_interface(self):
        with patch.object(gateway, "inspect", return_value=[{"ifname": "plwg0", "ifalias": "different"}]):
            with self.assertRaises(gateway.Refusal):
                gateway.owned_link({"publicKey": "example"})

    def test_endpoint_and_routes(self):
        summary = {"environment": "example", "interface": "plwg0", "wan": "eth0", "hostTable": "pathloom_host",
                   "localEndpoint": "192.0.2.10", "localExits": ["192.0.2.10"], "address": "10.71.0.1/24"}
        addresses = [{"ifname": "eth0", "flags": ["UP"],
                      "addr_info": [{"family": "inet", "scope": "global", "local": "192.0.2.10"}]}]
        routes = [{"dst": "default"}, {"dst": "10.71.0.0/24", "dev": "plwg0"}]
        gateway.preflight(summary, addresses, routes, True)
        for change in [{"environment": "assigned"}, {"localEndpoint": "192.0.2.11"},
                       {"localExits": ["192.0.2.11"]}, {"wan": "other"}, {"hostTable": ""}]:
            with self.assertRaises(gateway.Refusal):
                gateway.preflight(summary | change, addresses, routes, True)
        with self.assertRaises(gateway.Refusal):
            gateway.preflight(summary, addresses, routes + [{"dst": "10.71.0.0/25", "dev": "other"}], True)

    def test_detach_is_scoped(self):
        with patch.object(gateway, "run") as run:
            gateway.detach("pathloom_host", {"input": 12, "forward": 34})
        self.assertEqual(run.call_count, 2)
        self.assertEqual(run.call_args_list[0].kwargs["data"], run.call_args_list[1].kwargs["data"])
        commands = run.call_args.kwargs["data"].decode()
        self.assertIn("delete rule inet pathloom_host input handle 12", commands)
        self.assertIn("delete rule inet pathloom_host forward handle 34", commands)
        self.assertNotIn("flush ruleset", commands)
        self.assertNotIn("delete table inet", commands)


if __name__ == "__main__":
    unittest.main()
