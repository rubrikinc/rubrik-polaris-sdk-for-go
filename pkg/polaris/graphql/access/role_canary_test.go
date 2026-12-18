// Copyright 2026 Rubrik, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package access

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/testsetup"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/hierarchy"
)

// canaryRequiredOperations maps RSC version tags to the operations RSC
// automatically adds to a role when another operation is granted. The key is
// the granted operation and the value is the sorted list of operations RSC
// adds, excluding VIEW_CLUSTER_REFERENCE, which the canary test always grants.
// This is used by the canary test to detect changes to the required operations
// in RSC.
//
// When running against a specific RSC version, the test will use the required
// operations for the most recent version tag that is not newer than the
// deployment version. The version tags should be ordered from oldest to
// newest. Each entry can have multiple version tags to support different
// version formats (e.g., master-XXXXX and vYYYYMMDD-XX).
var canaryRequiredOperations = []struct {
	versionTags        []string
	requiredOperations map[Operation][]Operation
}{
	{
		// Base version, should be first in the list.
		versionTags: nil,
		requiredOperations: map[Operation][]Operation{
			"APPROVE_TPR_REQUEST":                     {"VIEW_TPR_POLICY", "VIEW_TPR_REQUEST"},
			"ASSIGN_COPY_SCHEDULES":                   {"VIEW_INVENTORY"},
			"ASSIGN_ROLE":                             {"VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"CANCEL_RUNNING_ACTIVITY":                 {"VIEW_NON_SYSTEM_EVENT"},
			"CANCEL_TPR_REQUEST":                      {"VIEW_TPR_REQUEST"},
			"CONFIGURE_DATA_CLASS_GLOBAL":             {"VIEW_DATA_CLASS_GLOBAL"},
			"CREATE_FAILOVER_GROUP":                   {"VIEW_FAILOVER_GROUP"},
			"CREATE_THREAT_HUNT":                      {"VIEW_THREAT_HUNT_RESULTS"},
			"DEACTIVATE_OTHERS_PERSONAL_ACCESS_TOKEN": {"VIEW_PERSONAL_ACCESS_TOKENS"},
			"DELETE_CDM_KERBEROS_REALM":               {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"DELETE_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"DELETE_REPORT":                           {"VIEW_REPORT"},
			"EDIT_ALERT_POLICY":                       {"VIEW_ALERT_POLICY"},
			"EDIT_CDM_NETWORK_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_NETWORK_SETTING"},
			"EDIT_CDM_SUPPORT_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SUPPORT_SETTING"},
			"EDIT_CDM_SYS_CONFIG":                     {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SYS_CONFIG"},
			"EDIT_SUPPRESS_EVENT_NOTIFICATION_RULE":   {"VIEW_SUPPRESS_EVENT_NOTIFICATION_RULE"},
			"EDIT_SYSTEM_PREFERENCE":                  {"VIEW_SYSTEM_PREFERENCE"},
			"EXPORT_DATA_CLASS_GLOBAL":                {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_ACCESS": {"ASSIGN_ROLE", "MANAGE_AUTH_DOMAIN", "MANAGE_CREDENTIALS", "MANAGE_LOCKOUT", "MANAGE_ROLE",
				"MANAGE_SECURITY_POLICY", "MANAGE_SERVICE_ACCOUNT", "MANAGE_SERVICE_ACCOUNT_CREDENTIALS", "MANAGE_USER",
				"VIEW_ACCESS", "VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_CDM_KERBEROS_REALM":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"MANAGE_CDM_USER":                          {"VIEW_CDM_USER"},
			"MANAGE_CERTIFICATE":                       {"VIEW_CERTIFICATE"},
			"MANAGE_CHILD_ACCOUNTS":                    {"VIEW_CHILD_ACCOUNTS"},
			"MANAGE_COPY_SCHEDULES":                    {"VIEW_COPY_SCHEDULES"},
			"MANAGE_CREDENTIALS":                       {"VIEW_USER"},
			"MANAGE_DSPM_INTEGRATIONS":                 {"VIEW_DSPM_INTEGRATIONS"},
			"MANAGE_FAILOVER_GROUP":                    {"VIEW_FAILOVER_GROUP"},
			"MANAGE_FEATURE_ENABLEMENT":                {"VIEW_FEATURE_ENABLEMENT"},
			"MANAGE_GOOGLE_SECOPS_INTEGRATION":         {"VIEW_GOOGLE_SECOPS_INTEGRATION"},
			"MANAGE_GUEST_OS_CREDENTIAL":               {"VIEW_GUEST_OS_CREDENTIAL"},
			"MANAGE_IDENTITY_RESILIENCY":               {"VIEW_IDENTITY_RESILIENCY"},
			"MANAGE_LOCKOUT":                           {"VIEW_USER"},
			"MANAGE_M365_JOURNAL_MIGRATION":            {"VIEW_M365_JOURNAL_MIGRATION"},
			"MANAGE_MAINTENANCE_MODE":                  {"VIEW_CLUSTER"},
			"MANAGE_OKTA_INTEGRATION":                  {"VIEW_OKTA_INTEGRATION"},
			"MANAGE_ORCHESTRATED_RECOVERY":             {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_PAN_XSOAR_INTEGRATION":             {"VIEW_PAN_XSOAR_INTEGRATION"},
			"MANAGE_RECOVERY_PLAN":                     {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_ROLE":                              {"VIEW_ROLE"},
			"MANAGE_RSCP_CLUSTER_SETTINGS":             {"VIEW_RSCP_CLUSTER"},
			"MANAGE_RSCP_UPGRADE":                      {"VIEW_RSCP_UPGRADE"},
			"MANAGE_SECURITY_POLICIES":                 {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SECURITY_POLICY":                   {"VIEW_SECURITY_POLICY"},
			"MANAGE_SECURITY_VIOLATIONS":               {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SERVICENOW_INTEGRATION":            {"VIEW_SERVICENOW_INTEGRATION"},
			"MANAGE_SERVICE_ACCOUNT":                   {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_SERVICE_ACCOUNT_CREDENTIALS":       {"VIEW_SERVICE_ACCOUNT"},
			"MANAGE_SPLUNK_INTEGRATION":                {"VIEW_SPLUNK_INTEGRATION"},
			"MANAGE_TPR_CONFIGURATION":                 {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_ENABLEMENT":                    {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_POLICY":                        {"VIEW_TPR_POLICY"},
			"MANAGE_USER":                              {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_WEBHOOKS":                          {"VIEW_WEBHOOKS"},
			"MANAGE_ZSCALER_DLP_INTEGRATION":           {"VIEW_ZSCALER_DLP_INTEGRATION"},
			"MODIFY_REPORT":                            {"VIEW_REPORT"},
			"PREVIEW_DATA_CLASSIFICATION_SAMPLES":      {"VIEW_DATA_CLASS_GLOBAL"},
			"REMEDIATE_IDENTITY_RESILIENCY_VIOLATIONS": {"MANAGE_IDENTITY_RESILIENCY", "VIEW_IDENTITY_RESILIENCY"},
			"SUSPEND_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"TAKE_REMEDIATION_ACTIONS":                 {"MANAGE_SECURITY_VIOLATIONS", "VIEW_DATA_CLASS_GLOBAL"},
			"USE_AS_COPY_TARGET":                       {"VIEW_INVENTORY"},
			"VIEW_ACCESS":                              {"VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"VIEW_CDM_KERBEROS_REALM":                  {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_NETWORK_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_REPORT":                          {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SUPPORT_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SYS_CONFIG":                      {"ACCESS_CDM_CLUSTER"},
			"VIEW_DATA_ACCESS_GOVERNANCE":              {"VIEW_DATA_CLASS_GLOBAL"},
			"VIEW_DATA_DETECTION_AND_RESPONSE_ALERTS":  {"VIEW_DATA_CLASS_GLOBAL"},
		},
	},
	{
		versionTags: []string{"master-102519"},
		requiredOperations: map[Operation][]Operation{
			"APPROVE_TPR_REQUEST":                     {"VIEW_TPR_POLICY", "VIEW_TPR_REQUEST"},
			"ASSIGN_COPY_SCHEDULES":                   {"VIEW_INVENTORY"},
			"ASSIGN_ROLE":                             {"VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"CANCEL_RUNNING_ACTIVITY":                 {"VIEW_NON_SYSTEM_EVENT"},
			"CANCEL_TPR_REQUEST":                      {"VIEW_TPR_REQUEST"},
			"CONFIGURE_DATA_CLASS_GLOBAL":             {"VIEW_DATA_CLASS_GLOBAL"},
			"CREATE_FAILOVER_GROUP":                   {"VIEW_FAILOVER_GROUP"},
			"CREATE_THREAT_HUNT":                      {"VIEW_THREAT_HUNT_RESULTS"},
			"DEACTIVATE_OTHERS_PERSONAL_ACCESS_TOKEN": {"VIEW_PERSONAL_ACCESS_TOKENS"},
			"DELETE_CDM_KERBEROS_REALM":               {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"DELETE_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"DELETE_REPORT":                           {"VIEW_REPORT"},
			"EDIT_ALERT_POLICY":                       {"VIEW_ALERT_POLICY"},
			"EDIT_CDM_NETWORK_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_NETWORK_SETTING"},
			"EDIT_CDM_SUPPORT_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SUPPORT_SETTING"},
			"EDIT_CDM_SYS_CONFIG":                     {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SYS_CONFIG"},
			"EDIT_SUPPRESS_EVENT_NOTIFICATION_RULE":   {"VIEW_SUPPRESS_EVENT_NOTIFICATION_RULE"},
			"EDIT_SYSTEM_PREFERENCE":                  {"VIEW_SYSTEM_PREFERENCE"},
			"EXPORT_DATA_CLASS_GLOBAL":                {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_ACCESS": {"ASSIGN_ROLE", "MANAGE_AUTH_DOMAIN", "MANAGE_CREDENTIALS", "MANAGE_LOCKOUT", "MANAGE_ROLE",
				"MANAGE_SECURITY_POLICY", "MANAGE_SERVICE_ACCOUNT", "MANAGE_SERVICE_ACCOUNT_CREDENTIALS", "MANAGE_USER",
				"VIEW_ACCESS", "VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_ACTIVITY_INVESTIGATIONS":           {"VIEW_ACTIVITY_INVESTIGATIONS"},
			"MANAGE_CDM_KERBEROS_REALM":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"MANAGE_CDM_USER":                          {"VIEW_CDM_USER"},
			"MANAGE_CERTIFICATE":                       {"VIEW_CERTIFICATE"},
			"MANAGE_CHILD_ACCOUNTS":                    {"VIEW_CHILD_ACCOUNTS"},
			"MANAGE_COPY_SCHEDULES":                    {"VIEW_COPY_SCHEDULES"},
			"MANAGE_CREDENTIALS":                       {"VIEW_USER"},
			"MANAGE_DSPM_INTEGRATIONS":                 {"VIEW_DSPM_INTEGRATIONS"},
			"MANAGE_FAILOVER_GROUP":                    {"VIEW_FAILOVER_GROUP"},
			"MANAGE_FEATURE_ENABLEMENT":                {"VIEW_FEATURE_ENABLEMENT"},
			"MANAGE_GOOGLE_SECOPS_INTEGRATION":         {"VIEW_GOOGLE_SECOPS_INTEGRATION"},
			"MANAGE_GUEST_OS_CREDENTIAL":               {"VIEW_GUEST_OS_CREDENTIAL"},
			"MANAGE_IDENTITY_RESILIENCY":               {"VIEW_IDENTITY_RESILIENCY"},
			"MANAGE_LOCKOUT":                           {"VIEW_USER"},
			"MANAGE_M365_JOURNAL_MIGRATION":            {"VIEW_M365_JOURNAL_MIGRATION"},
			"MANAGE_MAINTENANCE_MODE":                  {"VIEW_CLUSTER"},
			"MANAGE_OKTA_INTEGRATION":                  {"VIEW_OKTA_INTEGRATION"},
			"MANAGE_ORCHESTRATED_RECOVERY":             {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_PAN_XSOAR_INTEGRATION":             {"VIEW_PAN_XSOAR_INTEGRATION"},
			"MANAGE_RECOVERY_PLAN":                     {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_ROLE":                              {"VIEW_ROLE"},
			"MANAGE_RSCP_CLUSTER_SETTINGS":             {"VIEW_RSCP_CLUSTER"},
			"MANAGE_RSCP_UPGRADE":                      {"VIEW_RSCP_UPGRADE"},
			"MANAGE_SECURITY_POLICIES":                 {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SECURITY_POLICY":                   {"VIEW_SECURITY_POLICY"},
			"MANAGE_SECURITY_VIOLATIONS":               {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SERVICENOW_INTEGRATION":            {"VIEW_SERVICENOW_INTEGRATION"},
			"MANAGE_SERVICE_ACCOUNT":                   {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_SERVICE_ACCOUNT_CREDENTIALS":       {"VIEW_SERVICE_ACCOUNT"},
			"MANAGE_SPLUNK_INTEGRATION":                {"VIEW_SPLUNK_INTEGRATION"},
			"MANAGE_TPR_CONFIGURATION":                 {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_ENABLEMENT":                    {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_POLICY":                        {"VIEW_TPR_POLICY"},
			"MANAGE_USER":                              {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_WEBHOOKS":                          {"VIEW_WEBHOOKS"},
			"MANAGE_ZSCALER_DLP_INTEGRATION":           {"VIEW_ZSCALER_DLP_INTEGRATION"},
			"MODIFY_REPORT":                            {"VIEW_REPORT"},
			"PREVIEW_DATA_CLASSIFICATION_SAMPLES":      {"VIEW_DATA_CLASS_GLOBAL"},
			"REMEDIATE_IDENTITY_RESILIENCY_VIOLATIONS": {"MANAGE_IDENTITY_RESILIENCY", "VIEW_IDENTITY_RESILIENCY"},
			"SUSPEND_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"TAKE_REMEDIATION_ACTIONS":                 {"MANAGE_SECURITY_VIOLATIONS", "VIEW_DATA_CLASS_GLOBAL"},
			"USE_AS_COPY_TARGET":                       {"VIEW_INVENTORY"},
			"VIEW_ACCESS":                              {"VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"VIEW_CDM_KERBEROS_REALM":                  {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_NETWORK_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_REPORT":                          {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SUPPORT_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SYS_CONFIG":                      {"ACCESS_CDM_CLUSTER"},
			"VIEW_DATA_ACCESS_GOVERNANCE":              {"VIEW_DATA_CLASS_GLOBAL"},
			"VIEW_DATA_DETECTION_AND_RESPONSE_ALERTS":  {"VIEW_DATA_CLASS_GLOBAL"},
		},
	},
	{
		versionTags: []string{"master-102672"},
		requiredOperations: map[Operation][]Operation{
			"APPROVE_TPR_REQUEST":                     {"VIEW_TPR_POLICY", "VIEW_TPR_REQUEST"},
			"ASSIGN_COPY_SCHEDULES":                   {"VIEW_INVENTORY"},
			"ASSIGN_ROLE":                             {"VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"CANCEL_RUNNING_ACTIVITY":                 {"VIEW_NON_SYSTEM_EVENT"},
			"CANCEL_TPR_REQUEST":                      {"VIEW_TPR_REQUEST"},
			"CONFIGURE_DATA_CLASS_GLOBAL":             {"VIEW_DATA_CLASS_GLOBAL"},
			"CREATE_FAILOVER_GROUP":                   {"VIEW_FAILOVER_GROUP"},
			"CREATE_THREAT_HUNT":                      {"VIEW_THREAT_HUNT_RESULTS"},
			"DEACTIVATE_OTHERS_PERSONAL_ACCESS_TOKEN": {"VIEW_PERSONAL_ACCESS_TOKENS"},
			"DELETE_CDM_KERBEROS_REALM":               {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"DELETE_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"DELETE_REPORT":                           {"VIEW_REPORT"},
			"EDIT_ALERT_POLICY":                       {"VIEW_ALERT_POLICY"},
			"EDIT_CDM_NETWORK_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_NETWORK_SETTING"},
			"EDIT_CDM_SUPPORT_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SUPPORT_SETTING"},
			"EDIT_CDM_SYS_CONFIG":                     {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SYS_CONFIG"},
			"EDIT_SUPPRESS_EVENT_NOTIFICATION_RULE":   {"VIEW_SUPPRESS_EVENT_NOTIFICATION_RULE"},
			"EDIT_SYSTEM_PREFERENCE":                  {"VIEW_SYSTEM_PREFERENCE"},
			"EXPORT_DATA_CLASS_GLOBAL":                {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_ACCESS": {"ASSIGN_ROLE", "MANAGE_AUTH_DOMAIN", "MANAGE_CREDENTIALS", "MANAGE_LOCKOUT", "MANAGE_ROLE",
				"MANAGE_SECURITY_POLICY", "MANAGE_SERVICE_ACCOUNT", "MANAGE_SERVICE_ACCOUNT_CREDENTIALS", "MANAGE_USER",
				"VIEW_ACCESS", "VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_ACTIVITY_INVESTIGATIONS":           {"VIEW_ACTIVITY_INVESTIGATIONS"},
			"MANAGE_CDM_KERBEROS_REALM":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"MANAGE_CDM_USER":                          {"VIEW_CDM_USER"},
			"MANAGE_CDM_VCENTER_NFS_SECURITY":          {"VIEW_INVENTORY"},
			"MANAGE_CERTIFICATE":                       {"VIEW_CERTIFICATE"},
			"MANAGE_CHILD_ACCOUNTS":                    {"VIEW_CHILD_ACCOUNTS"},
			"MANAGE_COPY_SCHEDULES":                    {"VIEW_COPY_SCHEDULES"},
			"MANAGE_CREDENTIALS":                       {"VIEW_USER"},
			"MANAGE_DSPM_INTEGRATIONS":                 {"VIEW_DSPM_INTEGRATIONS"},
			"MANAGE_FAILOVER_GROUP":                    {"VIEW_FAILOVER_GROUP"},
			"MANAGE_FEATURE_ENABLEMENT":                {"VIEW_FEATURE_ENABLEMENT"},
			"MANAGE_GOOGLE_SECOPS_INTEGRATION":         {"VIEW_GOOGLE_SECOPS_INTEGRATION"},
			"MANAGE_GUEST_OS_CREDENTIAL":               {"VIEW_GUEST_OS_CREDENTIAL"},
			"MANAGE_IDENTITY_RESILIENCY":               {"VIEW_IDENTITY_RESILIENCY"},
			"MANAGE_LOCKOUT":                           {"VIEW_USER"},
			"MANAGE_M365_JOURNAL_MIGRATION":            {"VIEW_M365_JOURNAL_MIGRATION"},
			"MANAGE_MAINTENANCE_MODE":                  {"VIEW_CLUSTER"},
			"MANAGE_OKTA_INTEGRATION":                  {"VIEW_OKTA_INTEGRATION"},
			"MANAGE_ORCHESTRATED_RECOVERY":             {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_PAN_XSOAR_INTEGRATION":             {"VIEW_PAN_XSOAR_INTEGRATION"},
			"MANAGE_RECOVERY_PLAN":                     {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_ROLE":                              {"VIEW_ROLE"},
			"MANAGE_RSCP_CLUSTER_SETTINGS":             {"VIEW_RSCP_CLUSTER"},
			"MANAGE_RSCP_UPGRADE":                      {"VIEW_RSCP_UPGRADE"},
			"MANAGE_SECURITY_POLICIES":                 {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SECURITY_POLICY":                   {"VIEW_SECURITY_POLICY"},
			"MANAGE_SECURITY_VIOLATIONS":               {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SERVICENOW_INTEGRATION":            {"VIEW_SERVICENOW_INTEGRATION"},
			"MANAGE_SERVICE_ACCOUNT":                   {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_SERVICE_ACCOUNT_CREDENTIALS":       {"VIEW_SERVICE_ACCOUNT"},
			"MANAGE_SPLUNK_INTEGRATION":                {"VIEW_SPLUNK_INTEGRATION"},
			"MANAGE_TPR_CONFIGURATION":                 {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_ENABLEMENT":                    {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_POLICY":                        {"VIEW_TPR_POLICY"},
			"MANAGE_USER":                              {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_WEBHOOKS":                          {"VIEW_WEBHOOKS"},
			"MANAGE_ZSCALER_DLP_INTEGRATION":           {"VIEW_ZSCALER_DLP_INTEGRATION"},
			"MODIFY_REPORT":                            {"VIEW_REPORT"},
			"PREVIEW_DATA_CLASSIFICATION_SAMPLES":      {"VIEW_DATA_CLASS_GLOBAL"},
			"REBOOT_CLUSTER_NODES":                     {"VIEW_CLUSTER"},
			"REMEDIATE_IDENTITY_RESILIENCY_VIOLATIONS": {"MANAGE_IDENTITY_RESILIENCY", "VIEW_IDENTITY_RESILIENCY"},
			"SUSPEND_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"TAKE_REMEDIATION_ACTIONS":                 {"MANAGE_SECURITY_VIOLATIONS", "VIEW_DATA_CLASS_GLOBAL"},
			"USE_AS_COPY_TARGET":                       {"VIEW_INVENTORY"},
			"VIEW_ACCESS":                              {"VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"VIEW_CDM_KERBEROS_REALM":                  {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_NETWORK_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_REPORT":                          {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SUPPORT_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SYS_CONFIG":                      {"ACCESS_CDM_CLUSTER"},
			"VIEW_DATA_ACCESS_GOVERNANCE":              {"VIEW_DATA_CLASS_GLOBAL"},
			"VIEW_DATA_DETECTION_AND_RESPONSE_ALERTS":  {"VIEW_DATA_CLASS_GLOBAL"},
		},
	},
	{
		versionTags: []string{"master-102814"},
		requiredOperations: map[Operation][]Operation{
			"APPROVE_TPR_REQUEST":                     {"VIEW_TPR_POLICY", "VIEW_TPR_REQUEST"},
			"ASSIGN_COPY_SCHEDULES":                   {"VIEW_INVENTORY"},
			"ASSIGN_ROLE":                             {"VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"CANCEL_RUNNING_ACTIVITY":                 {"VIEW_NON_SYSTEM_EVENT"},
			"CANCEL_TPR_REQUEST":                      {"VIEW_TPR_REQUEST"},
			"CATEGORY_MANAGE_DATA_SOURCE":             {"CREATE_CLOUD_NATIVE_APPLICATION", "DELETE_CLOUD_NATIVE_APPLICATION", "EDIT_CLOUD_NATIVE_APPLICATION", "MANAGE_DATA_SOURCE"},
			"CATEGORY_PROTECTION":                     {"DELETE_SNAPSHOT", "MANAGE_CDP_IO_FILTER", "MANAGE_PROTECTION", "RESIZE_MANAGED_VOLUME", "TAKE_ON_DEMAND_SNAPSHOT", "UPLOAD_SNAPSHOT_ON_DEMAND"},
			"CATEGORY_RECOVERY":                       {"BROWSE_WORKLOAD_CONTENTS", "DOWNLOAD", "DOWNLOAD_FROM_ARCHIVAL_LOCATION", "DOWNLOAD_SNAPSHOT_FROM_REPLICATION_TARGET", "EXPORT_FILES", "EXPORT_SNAPSHOTS", "MANAGE_LOG_SHIPPING", "MOUNT", "RESTORE_TO_ORIGIN"},
			"CATEGORY_VIEW_DATA_SOURCE":               {"REFRESH_DATA_SOURCE", "VIEW_INVENTORY"},
			"CONFIGURE_DATA_CLASS_GLOBAL":             {"VIEW_DATA_CLASS_GLOBAL"},
			"CREATE_FAILOVER_GROUP":                   {"VIEW_FAILOVER_GROUP"},
			"CREATE_THREAT_HUNT":                      {"VIEW_THREAT_HUNT_RESULTS"},
			"DEACTIVATE_OTHERS_PERSONAL_ACCESS_TOKEN": {"VIEW_PERSONAL_ACCESS_TOKENS"},
			"DELETE_CDM_KERBEROS_REALM":               {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"DELETE_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"DELETE_REPORT":                           {"VIEW_REPORT"},
			"EDIT_ALERT_POLICY":                       {"VIEW_ALERT_POLICY"},
			"EDIT_CDM_NETWORK_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_NETWORK_SETTING"},
			"EDIT_CDM_SUPPORT_SETTING":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SUPPORT_SETTING"},
			"EDIT_CDM_SYS_CONFIG":                     {"ACCESS_CDM_CLUSTER", "VIEW_CDM_SYS_CONFIG"},
			"EDIT_SUPPRESS_EVENT_NOTIFICATION_RULE":   {"VIEW_SUPPRESS_EVENT_NOTIFICATION_RULE"},
			"EDIT_SYSTEM_PREFERENCE":                  {"VIEW_SYSTEM_PREFERENCE"},
			"EXPORT_DATA_CLASS_GLOBAL":                {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_ACCESS": {"ASSIGN_ROLE", "MANAGE_AUTH_DOMAIN", "MANAGE_CREDENTIALS", "MANAGE_LOCKOUT", "MANAGE_ROLE",
				"MANAGE_SECURITY_POLICY", "MANAGE_SERVICE_ACCOUNT", "MANAGE_SERVICE_ACCOUNT_CREDENTIALS", "MANAGE_USER",
				"VIEW_ACCESS", "VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_ACTIVITY_INVESTIGATIONS":           {"VIEW_ACTIVITY_INVESTIGATIONS"},
			"MANAGE_CDM_KERBEROS_REALM":                {"ACCESS_CDM_CLUSTER", "VIEW_CDM_KERBEROS_REALM"},
			"MANAGE_CDM_USER":                          {"VIEW_CDM_USER"},
			"MANAGE_CDM_VCENTER_NFS_SECURITY":          {"VIEW_INVENTORY"},
			"MANAGE_CERTIFICATE":                       {"VIEW_CERTIFICATE"},
			"MANAGE_CHILD_ACCOUNTS":                    {"VIEW_CHILD_ACCOUNTS"},
			"MANAGE_COPY_SCHEDULES":                    {"VIEW_COPY_SCHEDULES"},
			"MANAGE_CREDENTIALS":                       {"VIEW_USER"},
			"MANAGE_DSPM_INTEGRATIONS":                 {"VIEW_DSPM_INTEGRATIONS"},
			"MANAGE_FAILOVER_GROUP":                    {"VIEW_FAILOVER_GROUP"},
			"MANAGE_FEATURE_ENABLEMENT":                {"VIEW_FEATURE_ENABLEMENT"},
			"MANAGE_GOOGLE_SECOPS_INTEGRATION":         {"VIEW_GOOGLE_SECOPS_INTEGRATION"},
			"MANAGE_GUEST_OS_CREDENTIAL":               {"VIEW_GUEST_OS_CREDENTIAL"},
			"MANAGE_IDENTITY_RESILIENCY":               {"VIEW_IDENTITY_RESILIENCY"},
			"MANAGE_LOCKOUT":                           {"VIEW_USER"},
			"MANAGE_M365_JOURNAL_MIGRATION":            {"VIEW_M365_JOURNAL_MIGRATION"},
			"MANAGE_MAINTENANCE_MODE":                  {"VIEW_CLUSTER"},
			"MANAGE_OKTA_INTEGRATION":                  {"VIEW_OKTA_INTEGRATION"},
			"MANAGE_ORCHESTRATED_RECOVERY":             {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_PAN_XSOAR_INTEGRATION":             {"VIEW_PAN_XSOAR_INTEGRATION"},
			"MANAGE_RECOVERY_PLAN":                     {"VIEW_ORCHESTRATED_RECOVERY_APP"},
			"MANAGE_ROLE":                              {"VIEW_ROLE"},
			"MANAGE_RSCP_CLUSTER_SETTINGS":             {"VIEW_RSCP_CLUSTER"},
			"MANAGE_RSCP_UPGRADE":                      {"VIEW_RSCP_UPGRADE"},
			"MANAGE_SECURITY_POLICIES":                 {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SECURITY_POLICY":                   {"VIEW_SECURITY_POLICY"},
			"MANAGE_SECURITY_VIOLATIONS":               {"VIEW_DATA_CLASS_GLOBAL"},
			"MANAGE_SERVICENOW_INTEGRATION":            {"VIEW_SERVICENOW_INTEGRATION"},
			"MANAGE_SERVICE_ACCOUNT":                   {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_SERVICE_ACCOUNT_CREDENTIALS":       {"VIEW_SERVICE_ACCOUNT"},
			"MANAGE_SPLUNK_INTEGRATION":                {"VIEW_SPLUNK_INTEGRATION"},
			"MANAGE_TPR_CONFIGURATION":                 {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_ENABLEMENT":                    {"VIEW_TPR_CONFIGURATION"},
			"MANAGE_TPR_POLICY":                        {"VIEW_TPR_POLICY"},
			"MANAGE_USER":                              {"ASSIGN_ROLE", "VIEW_ROLE", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"MANAGE_WEBHOOKS":                          {"VIEW_WEBHOOKS"},
			"MANAGE_ZSCALER_DLP_INTEGRATION":           {"VIEW_ZSCALER_DLP_INTEGRATION"},
			"MODIFY_REPORT":                            {"VIEW_REPORT"},
			"PREVIEW_DATA_CLASSIFICATION_SAMPLES":      {"VIEW_DATA_CLASS_GLOBAL"},
			"REBOOT_CLUSTER_NODES":                     {"VIEW_CLUSTER"},
			"REMEDIATE_IDENTITY_RESILIENCY_VIOLATIONS": {"MANAGE_IDENTITY_RESILIENCY", "VIEW_IDENTITY_RESILIENCY"},
			"SUSPEND_CHILD_ACCOUNTS":                   {"VIEW_CHILD_ACCOUNTS"},
			"TAKE_REMEDIATION_ACTIONS":                 {"MANAGE_SECURITY_VIOLATIONS", "VIEW_DATA_CLASS_GLOBAL"},
			"USE_AS_COPY_TARGET":                       {"VIEW_INVENTORY"},
			"VIEW_ACCESS":                              {"VIEW_ROLE", "VIEW_SECURITY_POLICY", "VIEW_SERVICE_ACCOUNT", "VIEW_USER"},
			"VIEW_CDM_KERBEROS_REALM":                  {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_NETWORK_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_REPORT":                          {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SUPPORT_SETTING":                 {"ACCESS_CDM_CLUSTER"},
			"VIEW_CDM_SYS_CONFIG":                      {"ACCESS_CDM_CLUSTER"},
			"VIEW_DATA_ACCESS_GOVERNANCE":              {"VIEW_DATA_CLASS_GLOBAL"},
			"VIEW_DATA_DETECTION_AND_RESPONSE_ALERTS":  {"VIEW_DATA_CLASS_GLOBAL"},
		},
	},
}

// canaryRequiredOperationsForVersion returns the known required operations for
// the given RSC version. It finds the last version entry (from oldest to
// newest) where the deployment version is after or equal to the version tags.
// Entries without a matching version format are skipped.
func canaryRequiredOperationsForVersion(version graphql.Version) map[Operation][]Operation {
	result := canaryRequiredOperations[0].requiredOperations

	for _, entry := range canaryRequiredOperations {
		// Version is after or equal to the version tags if it's not before
		// them. Skip entries where no version tag matches the version format.
		before, err := version.Before(entry.versionTags...)
		if err == nil && !before {
			result = entry.requiredOperations
		}
	}

	return result
}

// TestRequiredOperationsCanary acts as a canary test to catch changes to the
// operations RSC automatically adds to a role when another operation is
// granted. It grants each operation of the Operation enum, one at a time, on
// one of the operation's applicable roots, reads the role back and compares
// the operations RSC added against the known required operations. If RSC adds
// or removes a required operation, this test will fail.
//
// Note, ENFORCE_STRICTER_PERMISSION_VALIDATIONS has to be enabled on the RSC
// account for some required operations to be automatically added.
func TestRequiredOperationsCanary(t *testing.T) {
	if !testsetup.BoolEnvSet("TEST_INTEGRATION") {
		t.Skipf("skipping due to env TEST_INTEGRATION not set")
	}

	// The base permission is granted together with every operation. It must be
	// an operation without any required operations.
	basePermission := Permission{
		Operation: string(OperationViewClusterReference),
		ObjectsForHierarchyTypes: []ObjectsForHierarchyType{{
			SnappableType: "AllSubHierarchyType",
			ObjectIDs:     []string{hierarchy.ClusterRoot},
		}},
	}

	name := "Integration Test Required Operations Canary " + uuid.NewString()
	roleID, err := CreateRole(t.Context(), client.GQL, CreateRoleParams{
		Name:        name,
		Description: "Test Role: Delete Me!",
		Permissions: []Permission{basePermission},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// The test context is canceled before cleanup functions run.
		if err := DeleteRole(context.Background(), client.GQL, roleID); err != nil {
			t.Error(err)
		}
	})

	operationValues, err := graphql.EnumValues(t.Context(), client.GQL, "Operation")
	if err != nil {
		t.Fatal(err)
	}

	// Grant each operation together with the base permission, resetting the
	// role each time so that an operation added for one operation can't hide
	// the same operation being added for another.
	got := make(map[Operation][]Operation)

	var skipped int
	for _, operationValue := range operationValues {
		operation := Operation(operationValue.Name)

		// The base operation is granted with every operation. UNRECOGNIZED is a
		// sentinel RSC returns for values it doesn't recognize, it can't be
		// used as input.
		if op := string(operation); op == basePermission.Operation || op == "UNRECOGNIZED" {
			continue
		}

		rootID, ok := findApplicableRoot(t, operation)
		if !ok {
			skipped++
			continue
		}

		permission := Permission{
			Operation: string(operation),
			ObjectsForHierarchyTypes: []ObjectsForHierarchyType{{
				SnappableType: "AllSubHierarchyType",
				ObjectIDs:     []string{rootID},
			}},
		}
		err = UpdateRole(t.Context(), client.GQL, UpdateRoleParams{
			ID: roleID,
			CreateRoleParams: CreateRoleParams{
				Name:        name,
				Description: "Test Role: Delete Me!",
				Permissions: []Permission{basePermission, permission},
			},
		})
		if err != nil {
			// RSC rejects operations which are behind a disabled feature flag
			// or which can't be granted to a custom role.
			skipped++
			continue
		}

		roles, err := RolesByIDs(t.Context(), client.GQL, []uuid.UUID{roleID})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(roles); n != 1 {
			t.Fatalf("expected a single role, got: %d", n)
		}

		got[operation] = []Operation{}
		for _, p := range roles[0].AssignedPermissions {
			if p.Operation != basePermission.Operation && p.Operation != permission.Operation {
				got[operation] = append(got[operation], Operation(p.Operation))
			}
		}
		slices.Sort(got[operation])
	}
	t.Logf("skipped %d operations which couldn't be granted", skipped)

	// Compare the operations RSC added against the known required operations.
	// Known required operations for operations which couldn't be tested are not
	// checked.
	want := canaryRequiredOperationsForVersion(version)
	for _, operationValue := range operationValues {
		operation := Operation(operationValue.Name)
		if _, ok := got[operation]; !ok {
			continue
		}
		if !slices.Equal(got[operation], want[operation]) {
			t.Errorf("RSC adds %v when %s is granted, known required operations are %v", got[operation],
				operation, want[operation])
		}
	}
}

// findApplicableRoot returns the ID of a root object the operation can be
// granted on. An operation without applicable roots has no root restriction,
// so GlobalResource is returned. GlobalResource is also preferred over other
// roots, since the operations RSC adds can depend on the root. Returns false
// if no applicable root allows the operation to be granted on the root object
// itself.
func findApplicableRoot(t *testing.T, operation Operation) (string, bool) {
	t.Helper()

	roots, err := ApplicableRootsForOperation(t.Context(), client.GQL, operation)
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) == 0 {
		return hierarchy.GlobalResource, true
	}

	rootID, ok := "", false
	for _, root := range roots {
		if root.Scope != RootScopeSelfOnly && root.Scope != RootScopeSelfAndDescendants {
			continue
		}
		if root.RootID == hierarchy.GlobalResource {
			return root.RootID, true
		}
		if !ok {
			rootID, ok = root.RootID, true
		}
	}

	return rootID, ok
}
