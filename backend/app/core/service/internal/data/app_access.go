package data

import (
	"context"
	"time"

	"github.com/tx7do/go-utils/trans"

	permissionV1 "go-wind-cms/api/gen/go/permission/service/v1"
	"go-wind-cms/app/core/service/internal/data/ent"
	"go-wind-cms/app/core/service/internal/data/ent/permission"
	"go-wind-cms/app/core/service/internal/data/ent/role"
	"go-wind-cms/app/core/service/internal/data/ent/rolepermission"
	"go-wind-cms/app/core/service/internal/data/ent/userrole"
	"go-wind-cms/pkg/constants"
)

// EnsureAppAccess 兼容已初始化的库。只在首次建角色时授权，重启不会覆盖后台的停用或撤权。
func (r *RoleRepo) EnsureAppAccess(ctx context.Context) error {
	db := r.entClient.Client()
	p := db.Permission.Query().Where(permission.CodeEQ(constants.SystemAccessAppPermissionCode))
	id, err := p.Clone().OnlyID(ctx)
	if ent.IsNotFound(err) {
		if err = r.permissionRepo.newPermissionCreate(constants.DefaultAppPermission).
			OnConflictColumns(permission.FieldCode).Ignore().Exec(ctx); err != nil {
			return err
		}
		id, err = p.OnlyID(ctx)
	}
	if err != nil {
		return err
	}
	existing := db.Role.Query().Where(role.TenantIDEQ(0), role.CodeEQ(constants.AppUserRoleCode))
	if found, err := existing.Clone().Exist(ctx); err != nil || found {
		return err
	}
	// 复用角色仓储，在同一事务写入角色、元数据和权限关联。
	_, err = r.Create(ctx, &permissionV1.CreateRoleRequest{Data: &permissionV1.Role{
		TenantId: trans.Ptr(int64(0)), Code: trans.Ptr(constants.AppUserRoleCode),
		Name: trans.Ptr("App 普通用户"), Type: permissionV1.Role_SYSTEM.Enum(),
		IsProtected: trans.Ptr(true), Status: permissionV1.Role_ON.Enum(),
		Permissions: []int64{id},
	}})
	if err != nil {
		// 另一个 Core 实例可能已提交了同一角色。
		if found, checkErr := existing.Exist(ctx); checkErr == nil && found {
			return nil
		}
	}
	return err
}

// AppRegistrationRoleID 仅允许自助注册绑定唯一、启用且只授予 App 访问权的系统角色。
func AppRegistrationRoleID(ctx context.Context, tx *ent.Tx) (int64, error) {
	id, err := tx.Role.Query().Where(role.TenantIDEQ(0), role.CodeEQ(constants.AppUserRoleCode),
		role.TypeEQ(role.TypeSystem), role.IsProtectedEQ(true), role.StatusEQ(role.StatusOn), role.DeletedAtIsNil()).OnlyID(ctx)
	if err != nil {
		return 0, err
	}
	binding, err := tx.RolePermission.Query().Where(rolepermission.RoleIDEQ(id)).Only(ctx)
	if err != nil {
		return 0, err
	}
	if binding.PermissionID == nil || binding.DeletedAt != nil || binding.Effect == nil || *binding.Effect != rolepermission.EffectAllow ||
		binding.Status == nil || *binding.Status != rolepermission.StatusOn {
		return 0, permissionV1.ErrorForbidden("invalid app role binding")
	}
	_, err = tx.Permission.Query().Where(permission.IDEQ(*binding.PermissionID),
		permission.CodeEQ(constants.SystemAccessAppPermissionCode), permission.StatusEQ(permission.StatusOn),
		permission.DeletedAtIsNil()).OnlyID(ctx)
	return id, err
}

// AppLoginRoles 只把允许访问 App 的有效角色写入移动端令牌。
func (r *RoleRepo) AppLoginRoles(ctx context.Context, userID int64) ([]string, error) {
	db := r.entClient.Client()
	now := time.Now()
	var ids, granted []int64
	err := db.UserRole.Query().Where(userrole.UserIDEQ(userID), userrole.TenantIDEQ(0),
		userrole.StatusEQ(userrole.StatusActive), userrole.DeletedAtIsNil(),
		userrole.Or(userrole.StartAtIsNil(), userrole.StartAtLTE(now)),
		userrole.Or(userrole.EndAtIsNil(), userrole.EndAtGT(now)),
	).Select(userrole.FieldRoleID).Scan(ctx, &ids)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	pid, err := db.Permission.Query().Where(permission.CodeEQ(constants.SystemAccessAppPermissionCode),
		permission.StatusEQ(permission.StatusOn), permission.DeletedAtIsNil()).OnlyID(ctx)
	if err != nil {
		return nil, err
	}
	err = db.RolePermission.Query().Where(rolepermission.RoleIDIn(ids...), rolepermission.PermissionIDEQ(pid),
		rolepermission.StatusEQ(rolepermission.StatusOn), rolepermission.EffectEQ(rolepermission.EffectAllow),
		rolepermission.DeletedAtIsNil()).Select(rolepermission.FieldRoleID).Scan(ctx, &granted)
	if err != nil || len(granted) == 0 {
		return nil, err
	}
	return db.Role.Query().Where(role.IDIn(granted...), role.TenantIDEQ(0), role.StatusEQ(role.StatusOn),
		role.DeletedAtIsNil()).Select(role.FieldCode).Strings(ctx)
}
