#!/usr/bin/env python3
"""
Domus MCP Server Package

A Model Context Protocol server that provides access to the Domus knowledge management API.
"""

__version__ = "1.1.1"
__author__ = "Domus Team"
__description__ = "Domus MCP Server - Model Context Protocol server for Domus API"

from domus_mcp_server import DomusClient, run

__all__ = ["DomusClient", "run"]
