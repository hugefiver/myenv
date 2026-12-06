package ui

import (
	"context"
	"errors"
	"net/http"

	"mihomotui/api"
)

type proxyCatalog struct {
	proxies   map[string]api.Proxy
	groups    []api.Proxy
	providers map[string]api.ProxyProvider
}

func loadProxyCatalog(ctx context.Context, cli *api.Client) (proxyCatalog, error) {
	type proxyResult struct {
		proxies map[string]api.Proxy
		err     error
	}
	type groupResult struct {
		groups []api.Proxy
		err    error
	}
	type providerResult struct {
		providers map[string]api.ProxyProvider
		err       error
	}
	proxiesCh := make(chan proxyResult, 1)
	groupsCh := make(chan groupResult, 1)
	providersCh := make(chan providerResult, 1)
	go func() {
		result, err := cli.Proxies(ctx)
		proxiesCh <- proxyResult{proxies: result, err: err}
	}()
	go func() {
		result, err := cli.Groups(ctx)
		groupsCh <- groupResult{groups: result, err: err}
	}()
	go func() {
		result, err := cli.ProxyProviders(ctx)
		if api.IsStatusCode(err, http.StatusNotFound) {
			err = nil
		}
		providersCh <- providerResult{providers: result, err: err}
	}()
	loadedProxies := <-proxiesCh
	loadedGroups := <-groupsCh
	loadedProviders := <-providersCh

	return proxyCatalog{
		proxies:   mergeProviderProxies(loadedProxies.proxies, loadedProviders.providers),
		groups:    loadedGroups.groups,
		providers: loadedProviders.providers,
	}, errors.Join(loadedProxies.err, loadedGroups.err, loadedProviders.err)
}

func mergeProviderProxies(proxies map[string]api.Proxy, providers map[string]api.ProxyProvider) map[string]api.Proxy {
	merged := make(map[string]api.Proxy, len(proxies))
	for name, proxy := range proxies {
		merged[name] = proxy
	}
	for providerName, provider := range providers {
		for _, proxy := range provider.Proxies {
			if provider.VehicleType != "Compatible" && proxy.ProviderName == "" {
				proxy.ProviderName = providerName
			}
			if _, exists := merged[proxy.Name]; !exists {
				merged[proxy.Name] = proxy
			}
		}
	}
	return merged
}

func measureProxyDelay(ctx context.Context, cli *api.Client, name string, proxies map[string]api.Proxy, providers map[string]api.ProxyProvider, testURL, expectedStatus string, timeoutMs int) (int, error) {
	proxy, ok := proxies[name]
	if ok && proxy.ProviderName != "" {
		if provider, hasProvider := providers[proxy.ProviderName]; hasProvider {
			if testURL == "" {
				testURL = provider.TestURL
			}
			if expectedStatus == "" {
				expectedStatus = provider.ExpectedStatus
			}
		}
		return cli.ProviderProxyDelay(ctx, proxy.ProviderName, name, testURL, expectedStatus, timeoutMs)
	}
	return cli.ProxyDelayWithOptions(ctx, name, testURL, expectedStatus, timeoutMs)
}
